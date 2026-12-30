package core

import (
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

const testPassword = "correct horse battery"

func deactivate(t *testing.T, f *fixture, a Actor) {
	t.Helper()
	if err := f.SetUserDeactivated(f.ctx, f.admin, a.UserID, true); err != nil {
		t.Fatal(err)
	}
}

func TestADeactivatedUserIsLockedOutAtOnce(t *testing.T) {
	f := newFixture(t)
	marta, sam := f.user("marta"), f.user("sam")
	if err := f.SetUserAdmin(f.ctx, f.admin, marta.UserID, true); err != nil {
		t.Fatal(err)
	}
	login, err := f.SignIn(f.ctx, "marta", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	session, err := f.ResolveSession(f.ctx, login.Token)
	if err != nil || session.UserID != marta.UserID {
		t.Fatalf("session %+v, %v", session, err)
	}
	token, err := f.IssueAgentToken(f.ctx, session, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := f.CreateInvitation(f.ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	forSam, err := f.CreatePasswordReset(f.ctx, session, sam.UserID)
	if err != nil {
		t.Fatal(err)
	}
	forMarta, err := f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
	if err != nil {
		t.Fatal(err)
	}
	live := f.NotificationFilter(login.Token)

	deactivate(t, f, marta)

	if a, err := f.ResolveSession(f.ctx, login.Token); err != nil || a.UserID != 0 {
		t.Errorf("the open session still resolves to %+v, %v", a, err)
	}
	if a, err := f.ResolveAgentToken(f.ctx, token.Token); err != nil || a.UserID != 0 {
		t.Errorf("the agent token still resolves to %+v, %v", a, err)
	}
	_, err = live(f.ctx, 0)
	requireCode(t, err, CodeUnauthenticated)
	for name, link := range map[string]*Invitation{"invitation": invitation, "reset for sam": forSam, "own reset": forMarta} {
		if _, err := f.RedeemInvitation(f.ctx, Actor{}, link.Token, "newcomer", "another good password", ""); err == nil {
			t.Errorf("the %s still works", name)
		}
	}
	_, err = f.CreateTeam(f.ctx, session, "Late", "LATE")
	requireCode(t, err, CodeUnauthenticated)
	_, err = f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
	requireCode(t, err, CodeInvalid)
	_, _, err = f.ResetAccount(f.ctx, "marta")
	requireCode(t, err, CodeConflict)
	_, err = f.SignIn(f.ctx, "marta", testPassword, "")
	requireCode(t, err, CodeForbidden)
	_, err = f.SignIn(f.ctx, "marta", "the wrong password", "")
	requireCode(t, err, CodeUnauthenticated)

	if err := f.SetUserDeactivated(f.ctx, f.admin, marta.UserID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.SignIn(f.ctx, "marta", testPassword, ""); err != nil {
		t.Fatalf("signing in after reactivation: %v", err)
	}
	if a, _ := f.ResolveAgentToken(f.ctx, token.Token); a.UserID != 0 {
		t.Error("reactivation brought the agent token back")
	}
	page, err := f.Log(f.ctx, f.admin, store.EventFilter{Field: "account"}, 0, 10)
	if err != nil || len(page.Events) != 2 || page.Events[1].NewValue != "deactivated" || page.Events[0].NewValue != "reactivated" {
		t.Fatalf("recorded %+v, %v", page, err)
	}
}

func TestADeactivatedUserKeepsTheirWorkAndGetsNoMore(t *testing.T) {
	w := newWorld(t)
	member := w.user("nadia")
	w.join(w.sol, member, "member")
	it := w.ticket(w.sol, member, "Nadia's work")
	assign := func(id, user int64) error {
		_, err := w.UpdateItem(w.ctx, w.marta, id, ItemPatch{AssigneeID: &user})
		return err
	}
	if err := assign(it.ID, member.UserID); err != nil {
		t.Fatal(err)
	}
	deactivate(t, w.fixture, member)

	got, err := w.GetItem(w.ctx, w.marta, it.ID)
	if err != nil || got.AssigneeID != member.UserID || got.AssigneeName != "nadia" || got.ReporterName != "nadia" {
		t.Fatalf("the ticket became %+v, %v", got, err)
	}
	if err := assign(it.ID, member.UserID); err != nil {
		t.Fatalf("saving the ticket with its assignee: %v", err)
	}
	other := w.ticket(w.sol, w.marta, "Someone else's")
	requireCode(t, assign(other.ID, member.UserID), CodeInvalid)
	_, err = w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID, Title: "New", AssigneeID: member.UserID})
	requireCode(t, err, CodeInvalid)
	requireCode(t, w.SetMember(w.ctx, w.admin, w.ter.ID, member.UserID, "member"), CodeInvalid)
	clone, err := w.Clone(w.ctx, w.marta, it.ID)
	if err != nil || clone.AssigneeID != 0 {
		t.Fatalf("the clone %+v, %v", clone, err)
	}
	members, err := w.ListMembers(w.ctx, w.marta, w.sol.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range members {
		if m.Deactivated != (m.Username == "nadia") {
			t.Errorf("member %+v", m)
		}
	}
}

func TestThereIsAlwaysAnActiveAdministrator(t *testing.T) {
	f := newFixture(t)
	requireCode(t, f.SetUserDeactivated(f.ctx, f.admin, f.admin.UserID, true), CodeInvalid)
	other := f.user("marta")
	requireCode(t, f.SetUserDeactivated(f.ctx, other, f.admin.UserID, true), CodeForbidden)

	demoted := other
	demoted.IsAdmin = true
	err := f.SetUserDeactivated(f.ctx, demoted, f.admin.UserID, true)
	requireCode(t, err, CodeConflict)
	if !strings.Contains(err.Error(), "at least one active") {
		t.Fatal(err)
	}
	requireCode(t, f.SetUserAdmin(f.ctx, demoted, f.admin.UserID, false), CodeConflict)

	if err := f.SetUserAdmin(f.ctx, f.admin, other.UserID, true); err != nil {
		t.Fatal(err)
	}
	deactivate(t, f, other)
	requireCode(t, f.SetUserDeactivated(f.ctx, demoted, f.admin.UserID, true), CodeUnauthenticated)
}
