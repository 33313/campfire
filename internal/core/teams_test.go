package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

func TestShortCodesAreUniqueAndSurviveArchival(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solstice", "SOL", f.admin)
	if err := f.ArchiveTeam(f.ctx, f.admin, team.ID, true); err != nil {
		t.Fatal(err)
	}
	_, err := f.CreateTeam(f.ctx, f.admin, "Solar", "sol")
	requireCode(t, err, CodeConflict)
}

func TestShortCodeValidation(t *testing.T) {
	f := newFixture(t)
	for _, bad := range []string{"S", "TOOLONGCODE", "SO L", "SOL-", "SOL1"} {
		if _, err := f.CreateTeam(f.ctx, f.admin, "T "+bad, bad); err == nil {
			t.Fatalf("short code %q was accepted", bad)
		}
	}
	for _, good := range []string{"AB", "3DX", "2024Q", "1234567A"} {
		team := f.team("T "+good, good, f.admin)
		it := f.ticket(team, "Findable")
		found, err := store.ItemByIdentifier(f.ctx, f.DB.R, good+"-1")
		if err != nil || found.ID != it.ID {
			t.Fatalf("%s-1 finds %d, %v; want %d", good, found.ID, err, it.ID)
		}
	}
}

func TestAnArchivedTeamTakesNoNewItems(t *testing.T) {
	w := newWorld(t)
	src := w.ticket(w.sol, w.marta, "Fit the boiler")
	if err := w.ArchiveTeam(w.ctx, w.admin, w.sol.ID, true); err != nil {
		t.Fatal(err)
	}
	create := func() error {
		_, err := w.CreateItem(w.ctx, w.marta, NewItem{Kind: store.KindTicket, TeamID: w.sol.ID, Title: "Lost"})
		return err
	}
	_, cloned := w.Clone(w.ctx, w.marta, src.ID)
	_, split := w.Split(w.ctx, w.marta, src.ID, []string{"Lost"}, true)
	for how, err := range map[string]error{"create": create(), "clone": cloned, "split": split} {
		if err == nil || !strings.Contains(err.Error(), "Solstice is archived") {
			t.Errorf("%s in an archived team: %v", how, err)
		}
	}
	if got, _ := w.GetItem(w.ctx, w.marta, src.ID); got.StateRole != store.RoleDefault {
		t.Fatal("the refused split rejected its source")
	}
	if err := w.ArchiveTeam(w.ctx, w.admin, w.sol.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := create(); err != nil {
		t.Fatalf("a restored team refused a ticket: %v", err)
	}
}

func TestTeamAndStateNamesAreBounded(t *testing.T) {
	f := newFixture(t)
	fits, long := strings.Repeat("ż", maxName), strings.Repeat("ż", maxName+1)
	team := f.team(fits, "SOL", f.admin)
	_, err := f.CreateTeam(f.ctx, f.admin, long, "TER")
	requireCode(t, err, CodeInvalid)
	requireCode(t, f.RenameTeam(f.ctx, f.admin, team.ID, long), CodeInvalid)
	_, err = f.CreateWorkState(f.ctx, f.admin, team.ID, long, "")
	requireCode(t, err, CodeInvalid)
	st, err := f.CreateWorkState(f.ctx, f.admin, team.ID, fits, "")
	if err != nil {
		t.Fatal(err)
	}
	requireCode(t, f.UpdateWorkState(f.ctx, f.admin, st.ID, long, "", 0), CodeInvalid)

	if _, err := f.DB.W.Exec(`UPDATE work_states SET name = ?, name_folded = ? WHERE id = ?`, long, long, st.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.UpdateWorkState(f.ctx, f.admin, st.ID, long, "", 2); err != nil {
		t.Fatalf("a state whose name was already too long can't be moved: %v", err)
	}
	if err := f.UpdateWorkState(f.ctx, f.admin, st.ID, "Blocked", "", 0); err != nil {
		t.Fatalf("a state whose name was already too long can't be renamed: %v", err)
	}
}

func TestATeamAlwaysHasAllFourRoles(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solstice", "SOL", f.admin)
	final := f.state(team, store.RoleFinal)

	err := f.UpdateWorkState(f.ctx, f.admin, final.ID, "Done", "", 0)
	requireCode(t, err, CodeInvalid)

	if got := f.state(team, store.RoleFinal); got.ID != final.ID {
		t.Fatal("the rolled-back update took the role away anyway")
	}
}

func TestMovingARoleTakesItFromTheStateThatHadIt(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solstice", "SOL", f.admin)
	old := f.state(team, store.RoleFinal)
	shipped, err := f.CreateWorkState(f.ctx, f.admin, team.ID, "Shipped", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.UpdateWorkState(f.ctx, f.admin, shipped.ID, "Shipped", store.RoleFinal, 0); err != nil {
		t.Fatal(err)
	}
	if got := f.state(team, store.RoleFinal); got.ID != shipped.ID {
		t.Fatalf("the final role is on state %d, want %d", got.ID, shipped.ID)
	}
	after, err := store.WorkStateByID(f.ctx, f.DB.R, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Role != "" {
		t.Fatalf("the old state kept the role %q", after.Role)
	}
	if e := f.events[len(f.events)-2]; e.EntityID != old.ID || e.OldValue != old.Name+" "+store.RoleFinal || e.NewValue != old.Name {
		t.Fatalf("the state that lost its role recorded %+v", e)
	}
}

func TestWorkStatesKeepAClearOrder(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solstice", "SOL", f.admin)
	add := func(name string) *store.WorkState {
		t.Helper()
		st, err := f.CreateWorkState(f.ctx, f.admin, team.ID, name, "")
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	inOrder := func(want ...string) {
		t.Helper()
		states, err := f.ListWorkStates(f.ctx, f.admin, team.ID)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for i, st := range states {
			got = append(got, st.Name)
			if st.Position != int64(i+1) {
				t.Errorf("%s is at position %d, want %d", st.Name, st.Position, i+1)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("order %v, want %v", got, want)
		}
	}
	move := func(st *store.WorkState, position int64) {
		t.Helper()
		if err := f.UpdateWorkState(f.ctx, f.admin, st.ID, "", st.Role, position); err != nil {
			t.Fatal(err)
		}
	}

	testing := add("Testing")
	inOrder("Backlog", "To Do", "In Progress", "In Review", "Testing", "Done", "Rejected")
	move(testing, 7)
	inOrder("Backlog", "To Do", "In Progress", "In Review", "Done", "Rejected", "Testing")
	f.events = nil
	move(testing, 99)
	if len(f.events) != 0 {
		t.Fatalf("a move to the same place logged %+v", f.events)
	}
	move(testing, 2)
	inOrder("Backlog", "Testing", "To Do", "In Progress", "In Review", "Done", "Rejected")
	if len(f.events) != 1 || f.events[0].OldValue != "Testing 7" || f.events[0].NewValue != "Testing 2" {
		t.Fatalf("one move logged %+v", f.events)
	}
	if err := f.DeleteWorkState(f.ctx, f.admin, testing.ID); err != nil {
		t.Fatal(err)
	}
	inOrder("Backlog", "To Do", "In Progress", "In Review", "Done", "Rejected")

	if _, err := f.DB.W.Exec(`UPDATE work_states SET position = 6 WHERE team_id = ? AND name IN ('Done', 'Rejected')`, team.ID); err != nil {
		t.Fatal(err)
	}
	add("Shipping")
	inOrder("Backlog", "To Do", "In Progress", "In Review", "Shipping", "Done", "Rejected")
}

func TestDeletingAStateHoldingARoleIsRefused(t *testing.T) {
	f := newFixture(t)
	team := f.team("Solstice", "SOL", f.admin)
	requireCode(t, f.DeleteWorkState(f.ctx, f.admin, f.state(team, store.RoleDefault).ID), CodeInvalid)
}

func TestOnlyTeamAdministratorsChangeATeam(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	team := f.team("Solstice", "SOL", f.admin)
	f.join(team, marta, "member")

	requireCode(t, f.RenameTeam(f.ctx, marta, team.ID, "Renamed"), CodeForbidden)
	requireCode(t, f.SetMember(f.ctx, marta, team.ID, marta.UserID, "admin"), CodeForbidden)
	if _, err := f.CreateWorkState(f.ctx, marta, team.ID, "Blocked", ""); err == nil {
		t.Fatal("a member added a work state")
	}
}

func TestInstanceAdministratorActsAsTeamAdministratorAnywhere(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	team, err := f.CreateTeam(f.ctx, f.admin, "Terra", "TER")
	if err != nil {
		t.Fatal(err)
	}
	f.join(team, marta, "admin")
	if err := f.RemoveMember(f.ctx, f.admin, team.ID, f.admin.UserID); err != nil {
		t.Fatal(err)
	}
	if err := f.RenameTeam(f.ctx, f.admin, team.ID, "Terra Nova"); err != nil {
		t.Fatalf("instance administrator refused on a team they left: %v", err)
	}
}

func TestRolesAreIndependentPerTeam(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	sol := f.team("Solstice", "SOL", f.admin)
	ter := f.team("Terra", "TER", f.admin)
	f.join(sol, marta, "admin")
	f.join(ter, marta, "member")

	if err := f.RenameTeam(f.ctx, marta, sol.ID, "Solstice II"); err != nil {
		t.Fatalf("team administrator refused in their own team: %v", err)
	}
	requireCode(t, f.RenameTeam(f.ctx, marta, ter.ID, "Terra II"), CodeForbidden)
}

func TestTeamProfileIsTheTeamAdministrators(t *testing.T) {
	w := newWorld(t)
	if err := w.SetTeamProfile(w.ctx, w.marta, w.sol.ID, "", "we fix boilers"); err == nil {
		t.Fatal("a member wrote the team's profile")
	} else {
		requireCode(t, err, CodeForbidden)
	}
	if err := w.SetTeamProfile(w.ctx, w.admin, w.sol.ID, "", "  We fix boilers.  "); err != nil {
		t.Fatal(err)
	}
	team, err := w.Team(w.ctx, w.sam, w.sol.ID)
	if err != nil {
		t.Fatal(err)
	}
	if team.Description != "We fix boilers." {
		t.Fatalf("description %q", team.Description)
	}
	if err := w.SetTeamProfile(w.ctx, w.admin, w.sol.ID, "data:text/html,<b>", ""); err == nil {
		t.Fatal("a non-image picture was accepted")
	}
}
