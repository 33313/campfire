package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

func TestBootstrapOnlyWorksOnAnEmptyInstance(t *testing.T) {
	f := newFixture(t)
	if _, err := f.Bootstrap(f.ctx, "second", "correct horse battery"); err == nil {
		t.Fatal("a second bootstrap was allowed")
	} else {
		requireCode(t, err, CodeForbidden)
	}
}

func TestSignInIssuesASessionAndResolvesIt(t *testing.T) {
	f := newFixture(t)
	res, err := f.SignIn(f.ctx, "root", "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Token == "" {
		t.Fatal("no session token")
	}
	a, err := f.ResolveSession(f.ctx, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	if a.UserID != f.admin.UserID || a.Username != f.admin.Username || !a.IsAdmin || a.SessionID == 0 {
		t.Fatalf("resolved actor %+v", a)
	}
	if a.AgentTokenID != 0 {
		t.Fatal("a browser session must not look like an agent call")
	}
}

func TestProfileShowsTheLastSignInNotTheLastRequest(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	signedIn := int64(1_700_000_000_000_000)
	f.Clock = func() int64 { return signedIn }
	res, err := f.SignIn(f.ctx, "root", "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	f.Clock = func() int64 { return signedIn + 3_600_000_000 }
	if _, err := f.ResolveSession(f.ctx, res.Token); err != nil {
		t.Fatal(err)
	}

	p, err := f.Profile(f.ctx, marta, "root")
	if err != nil {
		t.Fatal(err)
	}
	if p.User.LastLoginAt != signedIn {
		t.Fatalf("last login %d, want the sign-in at %d", p.User.LastLoginAt, signedIn)
	}
	never, err := f.Profile(f.ctx, f.admin, "marta")
	if err != nil {
		t.Fatal(err)
	}
	if never.User.LastLoginAt != 0 {
		t.Fatalf("an account that never signed in has last login %d", never.User.LastLoginAt)
	}
}

func TestSignInIsCaseInsensitiveOnUsername(t *testing.T) {
	f := newFixture(t)
	if _, err := f.SignIn(f.ctx, "ROOT", "correct horse battery", ""); err != nil {
		t.Fatalf("case-folded username rejected: %v", err)
	}
}

func TestSignInRejectsAWrongPassword(t *testing.T) {
	f := newFixture(t)
	_, err := f.SignIn(f.ctx, "root", "wrong password here", "")
	requireCode(t, err, CodeUnauthenticated)
}

func TestSignInThrottlesRepeatedFailures(t *testing.T) {
	f := newFixture(t)
	var last error
	for i := 0; i < signInAttempts+2; i++ {
		_, last = f.SignIn(f.ctx, "root", "wrong password here", "")
	}
	requireCode(t, last, CodeRateLimited)
	_, err := f.SignIn(f.ctx, "root", "correct horse battery", "")
	requireCode(t, err, CodeRateLimited)
}

func (f *fixture) guess(times int, username, address, browser string) error {
	ctx := auth.WithBrowser(auth.WithSource(f.ctx, address), browser)
	var last error
	for range times {
		_, last = f.SignIn(ctx, username, "wrong password here", "")
	}
	return last
}

func (f *fixture) attemptRows() (n int) {
	f.t.Helper()
	if err := f.DB.R.QueryRow(`SELECT count(*) FROM rate_limits`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestAStrangerCannotLockOutAUser(t *testing.T) {
	f := newFixture(t)
	f.later(0)
	mark, err := f.BrowserMark(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	requireCode(t, f.guess(200, "root", "203.0.113.7", ""), CodeRateLimited)
	if _, err := f.SignIn(auth.WithSource(f.ctx, "198.51.100.1"), "root", passphrase, ""); err != nil {
		t.Fatalf("guesses from one address blocked another: %v", err)
	}

	for i := range accountSignInAttempts / signInAttempts {
		requireCode(t, f.guess(signInAttempts, "root", fmt.Sprint("203.0.113.", i+1), ""), CodeUnauthenticated)
	}
	requireCode(t, f.guess(1, "root", "192.0.2.1", ""), CodeRateLimited)

	known := auth.WithBrowser(auth.WithSource(f.ctx, "203.0.113.1"), mark)
	if _, err := f.SignIn(known, "root", passphrase, ""); err != nil {
		t.Fatalf("a browser the user signed in with before: %v", err)
	}
	f.guess(signInAttempts, "root", "203.0.113.1", mark)
	_, err = f.SignIn(known, "root", passphrase, "")
	requireCode(t, err, CodeRateLimited)
}

func TestABrowserIsKnownOnlyForItsUserAndPassword(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	mark, err := f.BrowserMark(f.ctx, marta)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := auth.NewBrowserMark(auth.DecoyHash)
	if err != nil {
		t.Fatal(err)
	}
	for username, browser := range map[string]string{"root": mark, "nobody": forged} {
		f.guess(signInAttempts, username, "203.0.113.7", "")
		requireCode(t, f.guess(1, username, "203.0.113.7", browser), CodeRateLimited)
	}
	if err := f.ChangePassword(f.ctx, marta, passphrase, "a whole new passphrase"); err != nil {
		t.Fatal(err)
	}
	f.guess(signInAttempts, "marta", "203.0.113.7", "")
	requireCode(t, f.guess(1, "marta", "203.0.113.7", mark), CodeRateLimited)
}

func TestFailedSignInsAreForgottenAfterTheirWindow(t *testing.T) {
	f := newFixture(t)
	f.later(0)
	_, codes := f.turnOn2FA(f.admin)
	if _, err := f.redeem(f.resetLink(f.admin), "", passphrase, "000000"); err == nil {
		t.Fatal("a wrong code was accepted")
	}
	for i := range 20 {
		f.guess(1, fmt.Sprint("made-up-", i), "203.0.113.7", "")
	}
	f.later(time.Duration(signInWindow) * time.Microsecond)
	f.guess(1, "root", "203.0.113.7", "")
	if n := f.attemptRows(); n != 2 {
		t.Fatalf("%d records of failed attempts are left, want the last guess's two", n)
	}
	if _, err := f.SignIn(auth.WithSource(f.ctx, "203.0.113.7"), "root", passphrase, codes[0]); err != nil {
		t.Fatal(err)
	}
	if n := f.attemptRows(); n != 0 {
		t.Fatalf("%d records are left after signing in", n)
	}
}

func TestGuessingThePasswordFromAnOpenSessionIsLimited(t *testing.T) {
	const wrong = "wrong password here"
	f := newFixture(t)
	f.later(0)
	signIn := func() Actor {
		t.Helper()
		res, err := f.SignIn(f.ctx, "root", passphrase, "")
		if err != nil {
			t.Fatal(err)
		}
		a, err := f.ResolveSession(f.ctx, res.Token)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	guesses := []func(a Actor, password string) error{
		func(a Actor, password string) error {
			return f.ChangePassword(f.ctx, a, password, "a whole new passphrase")
		},
		func(a Actor, password string) error { return f.DisableTOTP(f.ctx, a, password) },
		func(a Actor, password string) error {
			_, err := f.CreateRecoveryCodes(f.ctx, a, password)
			return err
		},
	}
	open, elsewhere := signIn(), signIn()
	for i := range signInAttempts {
		requireCode(t, guesses[i%len(guesses)](open, wrong), CodeUnauthenticated)
	}
	for _, guess := range guesses {
		requireCode(t, guess(open, passphrase), CodeRateLimited)
	}
	signIn()
	if err := f.DisableTOTP(f.ctx, elsewhere, passphrase); err != nil {
		t.Fatalf("guesses in one session blocked another: %v", err)
	}
	f.later(time.Duration(signInWindow) * time.Microsecond)
	if err := f.ChangePassword(f.ctx, open, passphrase, "a whole new passphrase"); err != nil {
		t.Fatalf("still blocked after the window: %v", err)
	}
}

func TestSignOutInvalidatesTheSession(t *testing.T) {
	f := newFixture(t)
	res, _ := f.SignIn(f.ctx, "root", "correct horse battery", "")
	a, _ := f.ResolveSession(f.ctx, res.Token)
	if err := f.SignOut(f.ctx, a); err != nil {
		t.Fatal(err)
	}
	after, err := f.ResolveSession(f.ctx, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	if after.UserID != 0 {
		t.Fatal("the session still resolves after sign-out")
	}
}

func TestChangePasswordEndsEveryOtherSession(t *testing.T) {
	f := newFixture(t)
	first, _ := f.SignIn(f.ctx, "root", "correct horse battery", "")
	second, _ := f.SignIn(f.ctx, "root", "correct horse battery", "")
	a, _ := f.ResolveSession(f.ctx, first.Token)
	if err := f.ChangePassword(f.ctx, a, "correct horse battery", "another good passphrase"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.ResolveSession(f.ctx, second.Token); got.UserID != 0 {
		t.Fatal("another session outlived the password change")
	}
	if got, _ := f.ResolveSession(f.ctx, first.Token); got.UserID == 0 {
		t.Fatal("the caller was signed out of its own session")
	}
	if _, err := f.SignIn(f.ctx, "root", "another good passphrase", ""); err != nil {
		t.Fatalf("the new password does not work: %v", err)
	}
}

func TestAgentTokenResolvesToItsUserAndRevokesImmediately(t *testing.T) {
	f := newFixture(t)
	issued, err := f.IssueAgentToken(f.ctx, f.admin, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.ResolveAgentToken(f.ctx, issued.Token)
	if err != nil {
		t.Fatal(err)
	}
	if a.UserID != f.admin.UserID || a.Username != f.admin.Username || a.SessionID != 0 {
		t.Fatalf("token resolved to %+v", a)
	}
	if a.AgentTokenID != issued.Meta.ID {
		t.Fatal("the actor does not carry the token it arrived on")
	}
	if !a.IsAdmin {
		t.Fatal("the actor lost the user's own permissions")
	}
	if err := f.RevokeAgentToken(f.ctx, f.admin, issued.Meta.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := f.ResolveAgentToken(f.ctx, issued.Token)
	if after.UserID != 0 {
		t.Fatal("a revoked token still authenticates")
	}
}

func TestAgentCannotIssueOrRevokeTokens(t *testing.T) {
	f := newFixture(t)
	issued, _ := f.IssueAgentToken(f.ctx, f.admin, "laptop")
	agent, _ := f.ResolveAgentToken(f.ctx, issued.Token)

	_, err := f.IssueAgentToken(f.ctx, agent, "another")
	requireCode(t, err, CodeForbidden)
	requireCode(t, f.RevokeAgentToken(f.ctx, agent, issued.Meta.ID), CodeForbidden)
}

func TestPasswordResetLinkIsSingleUse(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	link, err := f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if link.Username != "marta" {
		t.Fatalf("reset link names %q", link.Username)
	}
	if _, err := f.redeem(link.Token, "", "a whole new passphrase", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.redeem(link.Token, "", "yet another passphrase", ""); err == nil {
		t.Fatal("a reset link was redeemed twice")
	}
	if _, err := f.SignIn(f.ctx, "marta", "a whole new passphrase", ""); err != nil {
		t.Fatalf("the reset password does not work: %v", err)
	}
}

func TestInvitationCreatesAnAccount(t *testing.T) {
	f := newFixture(t)
	link, err := f.CreateInvitation(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.redeem(link.Token, "jo", "a perfectly fine passphrase", "")
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := f.ResolveSession(f.ctx, res.Token); a.Username != "jo" || a.IsAdmin {
		t.Fatalf("the invitation signed in %+v, want jo without instance administration", a)
	}
	if _, err := f.SignIn(f.ctx, "jo", "a perfectly fine passphrase", ""); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyAnAdministratorCreatesAccounts(t *testing.T) {
	f := newFixture(t)
	marta := f.user("marta")
	_, err := f.CreateUser(f.ctx, marta, "intruder", "a perfectly fine passphrase", "", false)
	requireCode(t, err, CodeForbidden)
	_, err = f.CreateInvitation(f.ctx, marta)
	requireCode(t, err, CodeForbidden)
}

func TestTOTPGatesSignIn(t *testing.T) {
	f := newFixture(t)
	secret, _, err := f.SetupTOTP(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	code := totpNow(t, secret, f)
	if _, err := f.EnableTOTP(f.ctx, f.admin, secret, code); err != nil {
		t.Fatal(err)
	}
	res, err := f.SignIn(f.ctx, "root", "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	if !res.TOTPRequired || res.Token != "" {
		t.Fatal("a session was issued without the second factor")
	}
	next := f.Clock() + int64(30*time.Second/time.Microsecond)
	f.Clock = func() int64 { return next }
	res, err = f.SignIn(f.ctx, "root", "correct horse battery", totpNow(t, secret, f))
	if err != nil {
		t.Fatal(err)
	}
	if res.Token == "" {
		t.Fatal("the correct code did not produce a session")
	}
}

func TestSettingAPasswordEndsThatAccountsResetLinks(t *testing.T) {
	f := newFixture(t)
	marta, sam := f.user("marta"), f.user("sam")
	reset := func(a Actor) string {
		t.Helper()
		link, err := f.CreatePasswordReset(f.ctx, f.admin, a.UserID)
		if err != nil {
			t.Fatal(err)
		}
		return link.Token
	}
	redeem := func(token, username, password string) error {
		_, err := f.redeem(token, username, password, "")
		return err
	}
	invite, err := f.CreateInvitation(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	others := reset(sam)

	used, unused := reset(marta), reset(marta)
	if err := redeem(used, "", "a whole new passphrase"); err != nil {
		t.Fatal(err)
	}
	requireCode(t, redeem(unused, "", "from an old link"), CodeNotFound)

	unused = reset(marta)
	if err := f.ChangePassword(f.ctx, marta, "a whole new passphrase", "yet another passphrase"); err != nil {
		t.Fatal(err)
	}
	requireCode(t, redeem(unused, "", "from an old link"), CodeNotFound)
	if _, err := f.SignIn(f.ctx, "marta", "yet another passphrase", ""); err != nil {
		t.Fatalf("the last password set does not work: %v", err)
	}

	if err := redeem(others, "", "a whole new passphrase"); err != nil {
		t.Fatalf("someone else's reset link ended too: %v", err)
	}
	if err := redeem(invite.Token, "jo", "a perfectly fine passphrase"); err != nil {
		t.Fatalf("an invitation ended too: %v", err)
	}
}

func TestA2FACodeWorksOnce(t *testing.T) {
	const password, wrong, start = "correct horse battery", "wrong password here", int64(1_800_000_000)
	path := filepath.Join(t.TempDir(), "campfire.db")
	var f *fixture
	now := start
	open := func() {
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		f = &fixture{t: t, ctx: t.Context(), Service: New(db)}
		f.Clock = func() int64 { return now * 1_000_000 }
	}
	open()
	defer func() { f.DB.Close() }()
	u, err := f.Bootstrap(f.ctx, "root", password)
	if err != nil {
		t.Fatal(err)
	}
	root := Actor{UserID: u.ID}
	secret, _, err := f.SetupTOTP(f.ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	codeAt := func(at int64) string {
		t.Helper()
		code, err := auth.TOTPCode(secret, time.Unix(at, 0))
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	signIn := func(password, code string) error {
		_, err := f.SignIn(f.ctx, "root", password, code)
		return err
	}

	if _, err := f.EnableTOTP(f.ctx, root, secret, codeAt(start-30)); err != nil {
		t.Fatalf("setting up with the previous code: %v", err)
	}
	requireCode(t, signIn(password, codeAt(start-30)), CodeUnauthenticated)

	unknown, usedUp := signIn(wrong, codeAt(start)), signIn(wrong, codeAt(start-30))
	if unknown.Error() != usedUp.Error() {
		t.Fatalf("without the password a used code answers %q and a fresh one %q", usedUp, unknown)
	}
	if err := signIn(password, codeAt(start)); err != nil {
		t.Fatalf("a wrong password used up the code: %v", err)
	}

	f.DB.Close()
	open()
	requireCode(t, signIn(password, codeAt(start)), CodeUnauthenticated)

	if err := signIn(password, codeAt(start+30)); err != nil {
		t.Fatalf("the next code: %v", err)
	}
	for _, now = range []int64{start, start + 30, start + 60} {
		requireCode(t, signIn(password, codeAt(start+30)), CodeUnauthenticated)
	}
	requireCode(t, signIn(password, codeAt(start)), CodeUnauthenticated)
	if err := signIn(password, codeAt(start+60)); err != nil {
		t.Fatalf("the code after the reused one: %v", err)
	}
}

func TestOneCodeGivesOneSessionWhenUsedTwiceAtOnce(t *testing.T) {
	f := newFixture(t)
	secret, _, err := f.SetupTOTP(f.ctx, f.admin)
	if err != nil {
		t.Fatal(err)
	}
	f.Clock = func() int64 { return 1_800_000_000_000_000 }
	if _, err := f.EnableTOTP(f.ctx, f.admin, secret, totpNow(t, secret, f)); err != nil {
		t.Fatal(err)
	}
	f.Clock = func() int64 { return 1_800_000_030_000_000 }
	code := totpNow(t, secret, f)
	results := make(chan error, 4)
	for range cap(results) {
		go func() {
			_, err := f.SignIn(f.ctx, "root", "correct horse battery", code)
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
		t.Fatalf("one code opened %d sessions", sessions)
	}
}

func TestANew2FASecretStartsWithUnusedCodes(t *testing.T) {
	f := newFixture(t)
	f.Clock = func() int64 { return 1_800_000_000_000_000 }
	for range 2 {
		secret, _, err := f.SetupTOTP(f.ctx, f.admin)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.EnableTOTP(f.ctx, f.admin, secret, totpNow(t, secret, f)); err != nil {
			t.Fatalf("setting up 2FA: %v", err)
		}
		if err := f.DisableTOTP(f.ctx, f.admin, "correct horse battery"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEveryAccountEventReachesTheLog(t *testing.T) {
	f := newFixture(t)
	f.user("marta")
	var found bool
	events, err := store.ListEvents(f.ctx, f.DB.R, store.EventFilter{}, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Kind == store.EvUserCreated && e.NewValue == "marta" {
			found = true
		}
	}
	if !found {
		t.Fatal("creating an account wrote no event")
	}
}

func TestProfilePictureIsAnInlineImage(t *testing.T) {
	f := newFixture(t)
	const png = "data:image/png;base64," +
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	if err := f.UpdateProfile(f.ctx, f.admin, "root@example.invalid", png, ""); err != nil {
		t.Fatal(err)
	}
	users, err := f.ListUsers(f.ctx, f.admin, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if users[0].Avatar != png {
		t.Fatalf("avatar %q", users[0].Avatar)
	}

	for _, bad := range []string{
		"https://example.invalid/me.png",
		"data:text/html;base64,PHNjcmlwdD4=",
		"data:image/png;base64,not base64 at all !!!",
		"data:image/png;base64," + strings.Repeat("A", maxAvatar),
	} {
		if err := f.UpdateProfile(f.ctx, f.admin, "", bad, ""); err == nil {
			t.Fatalf("%.40q was accepted", bad)
		} else {
			requireCode(t, err, CodeInvalid)
		}
	}

	if err := f.UpdateProfile(f.ctx, f.admin, "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestTwoPeopleCanHaveTheSameContact(t *testing.T) {
	w := newWorld(t)
	for _, a := range []Actor{w.marta, w.sam} {
		if err := w.UpdateProfile(w.ctx, a, " @workshop on the shop chat ", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	made, err := w.CreateUser(w.ctx, w.admin, "ana", "correct horse battery", "@Workshop on the shop chat", false)
	if err != nil || made.Contact != "@Workshop on the shop chat" {
		t.Fatalf("created %+v: %v", made, err)
	}
	p, err := w.Profile(w.ctx, w.marta, "sam")
	if err != nil || p.User.Contact != "@workshop on the shop chat" {
		t.Fatalf("read %+v: %v", p, err)
	}
	requireCode(t, w.UpdateProfile(w.ctx, w.marta, strings.Repeat("x", maxContact+1), "", ""), CodeInvalid)
}

func TestOnlyAdministratorsSeeAnotherUsers2FA(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		who   Actor
		about string
		told  bool
	}{
		{w.admin, "marta", true}, {w.marta, "marta", true}, {w.sam, "marta", false}, {w.marta, "root", false},
	} {
		p, err := w.Profile(w.ctx, c.who, c.about)
		if err != nil {
			t.Fatal(err)
		}
		users, err := w.ListUsers(w.ctx, c.who, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		listed := users[slices.IndexFunc(users, func(u *User) bool { return u.Username == c.about })]
		if (p.User.HasTOTP != nil) != c.told || (listed.HasTOTP != nil) != c.told {
			t.Errorf("%s about %s: profile %v, list %v, want told %v",
				c.who.Username, c.about, p.User.HasTOTP, listed.HasTOTP, c.told)
		}
	}
}

func TestProfileIsReadableByAnyoneAndScopesActivityByRole(t *testing.T) {
	w := newWorld(t)

	if err := w.UpdateProfile(w.ctx, w.marta, "marta@example.invalid", "",
		"  Fixes boilers. Find me in the workshop.  "); err != nil {
		t.Fatal(err)
	}
	w.ticket(w.sol, w.marta, "a ticket marta reported")

	p, err := w.Profile(w.ctx, w.sam, "MARTA")
	if err != nil {
		t.Fatal(err)
	}
	if p.User.Username != "marta" {
		t.Fatalf("username %q", p.User.Username)
	}
	if p.User.Bio != "Fixes boilers. Find me in the workshop." {
		t.Fatalf("bio %q is not trimmed prose", p.User.Bio)
	}
	if p.User.Contact != "marta@example.invalid" {
		t.Fatalf("contact %q", p.User.Contact)
	}
	if len(p.User.Teams) != 1 || p.User.Teams[0].ShortCode != "SOL" {
		t.Fatalf("teams %+v", p.User.Teams)
	}
	if len(p.Activity) == 0 {
		t.Fatal("no activity for a user who has just reported a ticket")
	}
	for _, e := range p.Activity {
		if e.TeamID == 0 {
			t.Fatalf("event %d has no team and is instance-level; a non-administrator "+
				"must not read it here", e.Seq)
		}
	}

	full, err := w.Profile(w.ctx, w.admin, "marta")
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Activity) <= len(p.Activity) {
		t.Fatalf("an administrator saw %d events, a member saw %d; the instance-level "+
			"ones are missing", len(full.Activity), len(p.Activity))
	}

	if _, err := w.Profile(w.ctx, w.sam, "nobody"); err == nil {
		t.Fatal("a profile was returned for an account that does not exist")
	} else {
		requireCode(t, err, CodeNotFound)
	}
}
