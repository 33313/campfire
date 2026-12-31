package core

import (
	"database/sql"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/33313/campfire/internal/require"
	"github.com/33313/campfire/internal/store"
)

func (f *fixture) resetLink(a Actor) string {
	f.t.Helper()
	link, err := f.CreatePasswordReset(f.ctx, f.admin, a.UserID)
	require.NoError(f.t, err)
	return link.Token
}

func (f *fixture) later(by time.Duration) {
	at := f.Clock() + int64(by/time.Microsecond)
	f.Clock = func() int64 { return at }
}

func TestAPasswordResetWith2FANeedsACode(t *testing.T) {
	const next = "a whole new passphrase"
	f := newFixture(t)
	marta := f.user("marta")
	f.later(0)
	secret, codes := f.turnOn2FA(marta)
	usedUp := totpNow(t, secret, f)
	open, err := f.SignIn(f.ctx, "marta", passphrase, codes[0])
	require.NoError(t, err)
	link, before := f.resetLink(marta), f.passwordOf(marta.UserID)

	untouched := func(what string) {
		t.Helper()
		if f.passwordOf(marta.UserID) != before {
			t.Fatalf("%s changed the password", what)
		}
		if a, _ := f.ResolveSession(f.ctx, open.Token); a.UserID != marta.UserID {
			t.Fatalf("%s ended the open session", what)
		}
		if kind, err := f.LinkKind(f.ctx, link); err != nil || kind != "reset" {
			t.Fatalf("%s used up the link: %q, %v", what, kind, err)
		}
	}
	res, err := f.redeem(link, "", next, " ")
	if err != nil || res != (SignInResult{TOTPRequired: true}) {
		t.Fatalf("without a code: %+v, %v; want only that one is needed", res, err)
	}
	untouched("a missing code")
	for what, code := range map[string]string{
		"a wrong code": "000000", "a used code": usedUp, "a used recovery code": codes[0],
	} {
		_, err := f.redeem(link, "", next, code)
		requireCode(t, err, CodeUnauthenticated)
		untouched(what)
	}

	f.later(30 * time.Second)
	res, err = f.redeem(link, "", next, totpNow(t, secret, f))
	require.NoError(t, err)
	if a, _ := f.ResolveSession(f.ctx, res.Token); a.UserID != marta.UserID {
		t.Fatalf("the reset signed in %+v, want marta", a)
	}
	if a, _ := f.ResolveSession(f.ctx, open.Token); a.UserID != 0 {
		t.Fatal("an older session outlived the reset")
	}
	_, err = f.LinkKind(f.ctx, link)
	requireCode(t, err, CodeNotFound)

	res, err = f.redeem(f.resetLink(marta), "", "yet another passphrase", codes[1])
	if err != nil || res.Token == "" || *res.RecoveryCodesLeft != recoveryCodes-2 {
		t.Fatalf("with a recovery code: %+v, %v", res, err)
	}
	if res, err := f.SignIn(f.ctx, "marta", "yet another passphrase", ""); err != nil || !res.TOTPRequired {
		t.Fatalf("2FA did not survive the resets: %+v, %v", res, err)
	}
	want := []string{"marta|totp||enabled", "marta|recovery_code||used", "nobody|password||reset",
		"nobody|password||reset", "nobody|recovery_code||used"}
	if got := f.accountEvents(marta.UserID); !slices.Equal(got, want) {
		t.Fatalf("logged %q, want %q", got, want)
	}
}

func TestGuessingCodesOnAResetLinkIsLimited(t *testing.T) {
	const next = "a whole new passphrase"
	f := newFixture(t)
	marta := f.user("marta")
	_, codes := f.turnOn2FA(marta)
	link := f.resetLink(marta)
	guess := func() {
		t.Helper()
		for range signInAttempts {
			_, err := f.redeem(link, "", next, "000000")
			requireCode(t, err, CodeUnauthenticated)
		}
		_, err := f.redeem(link, "", next, codes[0])
		requireCode(t, err, CodeRateLimited)
	}
	guess()
	if _, err := f.SignIn(f.ctx, "marta", passphrase, codes[1]); err != nil {
		t.Fatalf("guessing on the link blocked signing in: %v", err)
	}
	f.later(time.Duration(signInWindow) * time.Microsecond)
	guess()
	if _, err := f.redeem(f.resetLink(marta), "", next, codes[0]); err != nil {
		t.Fatalf("guessing on one link blocked another: %v", err)
	}
}

func TestAPasswordResetGetsPastBlockedSignIns(t *testing.T) {
	const next = "a whole new passphrase"
	f := newFixture(t)
	marta := f.user("marta")
	for range signInAttempts {
		f.SignIn(f.ctx, "marta", "wrong password here", "")
	}
	_, err := f.SignIn(f.ctx, "marta", passphrase, "")
	requireCode(t, err, CodeRateLimited)
	if res, err := f.redeem(f.resetLink(marta), "", next, ""); err != nil || res.Token == "" {
		t.Fatalf("the reset did not sign in: %+v, %v", res, err)
	}
	if _, err := f.SignIn(f.ctx, "marta", next, ""); err != nil {
		t.Fatalf("signing in elsewhere after the reset: %v", err)
	}
}

func Test2FATurnedOnDuringAResetIsNotSkipped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		marta := f.user("marta")
		link, before := f.resetLink(marta), f.passwordOf(marta.UserID)
		redeem := func() error {
			_, err := f.redeem(link, "", "a whole new passphrase", "")
			return err
		}
		requireCode(t, f.whileWaitingToHash(redeem, func() {
			f.inStore(func(tx *sql.Tx) error {
				return store.SetTOTPSecret(f.ctx, tx, marta.UserID, "JBSWY3DPEHPK3PXP")
			})
		}), CodeConflict)
		if f.passwordOf(marta.UserID) != before {
			t.Fatal("the reset went through without a code")
		}
	})
}
