package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/33313/campfire/internal/store"
)

const passphrase = "correct horse battery"

func (f *fixture) turnOn2FA(a Actor) (secret string, codes []string) {
	f.t.Helper()
	secret, _, err := f.SetupTOTP(f.ctx, a)
	if err != nil {
		f.t.Fatal(err)
	}
	codes, err = f.EnableTOTP(f.ctx, a, secret, totpNow(f.t, secret, f))
	if err != nil {
		f.t.Fatal(err)
	}
	return secret, codes
}

func (f *fixture) redeem(token, username, password, code string) (SignInResult, error) {
	f.t.Helper()
	return f.RedeemInvitation(f.ctx, Actor{}, token, username, password, code)
}

func (f *fixture) codesLeft(a Actor) int {
	f.t.Helper()
	n, err := f.RecoveryCodesLeft(f.ctx, a)
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) accountEvents(userID int64) []string {
	f.t.Helper()
	events, err := store.ListEvents(f.ctx, f.DB.R, store.EventFilter{}, 0, 200)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		if e.Kind == store.EvUserUpdated && e.EntityID == userID {
			by := e.ActorName
			if by == "" {
				by = "nobody"
			}
			out = append(out, strings.Join([]string{by, e.Field, e.OldValue, e.NewValue}, "|"))
		}
	}
	slices.Reverse(out)
	return out
}

func TestEachRecoveryCodeSignsInOnce(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	_, codes := f.turnOn2FA(marta)
	if len(codes) != recoveryCodes || f.codesLeft(marta) != recoveryCodes {
		t.Fatalf("got %d codes, %d left, want %d", len(codes), f.codesLeft(marta), recoveryCodes)
	}

	_, err := f.SignIn(f.ctx, "marta", "wrong password here", codes[0])
	requireCode(t, err, CodeUnauthenticated)
	typed := strings.ToUpper(strings.ReplaceAll(codes[0], "-", " "))
	res, err := f.SignIn(f.ctx, "marta", passphrase, " "+typed+" ")
	if err != nil {
		t.Fatalf("a recovery code: %v", err)
	}
	if res.Token == "" || res.RecoveryCodesLeft == nil || *res.RecoveryCodesLeft != recoveryCodes-1 {
		t.Fatalf("signed in with %+v, want a session and %d codes left", res, recoveryCodes-1)
	}
	_, err = f.SignIn(f.ctx, "marta", passphrase, codes[0])
	requireCode(t, err, CodeUnauthenticated)
	if _, err := f.SignIn(f.ctx, "marta", passphrase, codes[1]); err != nil {
		t.Fatalf("the next recovery code: %v", err)
	}

	_, others := f.turnOn2FA(f.admin)
	_, err = f.SignIn(f.ctx, "marta", passphrase, others[0])
	requireCode(t, err, CodeUnauthenticated)
}

func TestARecoveryCodeUsedTwiceAtOnceGivesOneSession(t *testing.T) {
	f := newFixture(t)
	_, codes := f.turnOn2FA(f.admin)
	results := make(chan error, 4)
	for range cap(results) {
		go func() {
			_, err := f.SignIn(f.ctx, "root", passphrase, codes[0])
			results <- err
		}()
	}
	sessions := 0
	for range cap(results) {
		if err := <-results; err == nil {
			sessions++
		} else {
			requireCode(t, err, CodeUnauthenticated)
		}
	}
	if sessions != 1 {
		t.Fatalf("one recovery code opened %d sessions", sessions)
	}
}

func TestGuessingRecoveryCodesHitsTheAttemptLimit(t *testing.T) {
	f := newFixture(t)
	_, codes := f.turnOn2FA(f.admin)
	for range signInAttempts {
		_, err := f.SignIn(f.ctx, "root", passphrase, "aaaa-aaaa-aaaa-aaaa")
		requireCode(t, err, CodeUnauthenticated)
	}
	_, err := f.SignIn(f.ctx, "root", passphrase, codes[0])
	requireCode(t, err, CodeRateLimited)
}

func TestNewRecoveryCodesReplaceTheOldOnes(t *testing.T) {
	f := newFixture(t)
	_, err := f.CreateRecoveryCodes(f.ctx, f.admin, passphrase)
	requireCode(t, err, CodeConflict)

	_, old := f.turnOn2FA(f.admin)
	_, err = f.CreateRecoveryCodes(f.ctx, f.admin, "wrong password here")
	requireCode(t, err, CodeUnauthenticated)
	fresh, err := f.CreateRecoveryCodes(f.ctx, f.admin, passphrase)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.SignIn(f.ctx, "root", passphrase, old[0])
	requireCode(t, err, CodeUnauthenticated)
	if _, err := f.SignIn(f.ctx, "root", passphrase, fresh[0]); err != nil {
		t.Fatal(err)
	}

	if err := f.DisableTOTP(f.ctx, f.admin, passphrase); err != nil {
		t.Fatal(err)
	}
	if n := f.codesLeft(f.admin); n != 0 {
		t.Fatalf("%d recovery codes outlived 2FA", n)
	}
	f.turnOn2FA(f.admin)
	_, err = f.SignIn(f.ctx, "root", passphrase, fresh[1])
	requireCode(t, err, CodeUnauthenticated)
}

func TestAnOpenSessionCannotReplace2FA(t *testing.T) {
	f := newFixture(t)
	secret, codes := f.turnOn2FA(f.admin)
	other, _, err := f.SetupTOTP(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, next := range []string{other, secret} {
		_, err = f.EnableTOTP(f.ctx, f.admin, next, totpNow(t, next, f))
		requireCode(t, err, CodeConflict)
	}
	requireCode(t, f.ResetTOTP(f.ctx, f.admin, f.admin.UserID), CodeInvalid)
	if _, err := f.SignIn(f.ctx, "root", passphrase, codes[0]); err != nil {
		t.Fatalf("the refused attempts changed 2FA: %v", err)
	}
}

func TestAnAdministratorResets2FA(t *testing.T) {
	f := newFixture(t)
	marta, sam := f.user("marta"), f.user("sam")
	requireCode(t, f.ResetTOTP(f.ctx, f.admin, marta.UserID), CodeConflict)
	requireCode(t, f.ResetTOTP(f.ctx, f.admin, 999), CodeNotFound)
	_, codes := f.turnOn2FA(marta)
	requireCode(t, f.ResetTOTP(f.ctx, sam, marta.UserID), CodeForbidden)

	open, err := f.SignIn(f.ctx, "marta", passphrase, codes[0])
	if err != nil {
		t.Fatal(err)
	}
	link, err := f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
	if err != nil {
		t.Fatal(err)
	}
	for range signInAttempts + 1 {
		f.SignIn(f.ctx, "marta", passphrase, "000000")
	}

	if err := f.ResetTOTP(f.ctx, f.admin, marta.UserID); err != nil {
		t.Fatal(err)
	}
	if a, _ := f.ResolveSession(f.ctx, open.Token); a.UserID != 0 {
		t.Fatal("a session outlived the reset")
	}
	_, err = f.redeem(link.Token, "", "from an old link", "")
	requireCode(t, err, CodeNotFound)
	if n := f.codesLeft(marta); n != 0 {
		t.Fatalf("%d recovery codes outlived the reset", n)
	}
	res, err := f.SignIn(f.ctx, "marta", passphrase, "")
	if err != nil || res.Token == "" {
		t.Fatalf("the password alone after the reset: %+v, %v", res, err)
	}

	want := []string{"marta|totp||enabled", "marta|recovery_code||used", "root|totp|enabled|reset"}
	if got := f.accountEvents(marta.UserID); !slices.Equal(got, want) {
		t.Fatalf("logged %q, want %q", got, want)
	}
}

func TestResettingTheOnlyAdministratorFromTheCommandLine(t *testing.T) {
	f := newFixture(t)
	_, codes := f.turnOn2FA(f.admin)
	open, err := f.SignIn(f.ctx, "root", passphrase, codes[0])
	if err != nil {
		t.Fatal(err)
	}
	link, err := f.CreatePasswordReset(f.ctx, f.admin, f.admin.UserID)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = f.ResetAccount(f.ctx, "nobody")
	requireCode(t, err, CodeNotFound)
	u, password, err := f.ResetAccount(f.ctx, "ROOT")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "root" || validatePassword(password) != nil {
		t.Fatalf("reset %q with password %q", u.Username, password)
	}
	if a, _ := f.ResolveSession(f.ctx, open.Token); a.UserID != 0 {
		t.Fatal("a session outlived the reset")
	}
	_, err = f.redeem(link.Token, "", "from an old link", "")
	requireCode(t, err, CodeNotFound)
	_, err = f.SignIn(f.ctx, "root", passphrase, "")
	requireCode(t, err, CodeUnauthenticated)
	res, err := f.SignIn(f.ctx, "root", password, "")
	if err != nil || res.Token == "" || !res.User.IsAdmin {
		t.Fatalf("the new password: %+v, %v", res, err)
	}

	const how = "reset from the command line"
	got := f.accountEvents(f.admin.UserID)
	want := []string{"root|totp||enabled", "root|recovery_code||used",
		"nobody|password||" + how, "nobody|totp|enabled|" + how}
	if !slices.Equal(got, want) {
		t.Fatalf("logged %q, want %q", got, want)
	}
}
