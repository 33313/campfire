package core

import (
	"database/sql"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/store"
)

func (f *fixture) whileWaitingToHash(do func() error, meanwhile func()) error {
	f.t.Helper()
	held := make([]*auth.Turn, auth.Turns)
	for i := range held {
		turn, err := auth.TakeTurn(f.ctx)
		if err != nil {
			f.t.Fatal(err)
		}
		held[i] = turn
	}
	result := make(chan error, 1)
	go func() { result <- do() }()
	synctest.Wait()
	select {
	case err := <-result:
		f.t.Fatalf("finished without waiting for a turn to hash: %v", err)
	default:
	}
	meanwhile()
	for _, turn := range held {
		turn.Done()
	}
	return <-result
}

func (f *fixture) inStore(fn func(tx *sql.Tx) error) {
	f.t.Helper()
	if err := f.DB.Write(f.ctx, fn); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) passwordOf(userID int64) string {
	f.t.Helper()
	u, err := store.UserByID(f.ctx, f.DB.R, userID)
	if err != nil {
		f.t.Fatal(err)
	}
	return u.PasswordHash
}

func TestHashingNeverHoldsUpASave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		marta := f.user("marta")
		reset, err := f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
		if err != nil {
			t.Fatal(err)
		}
		invite, err := f.CreateInvitation(f.ctx, f.admin)
		if err != nil {
			t.Fatal(err)
		}
		save := func() {
			if err := f.UpdateProfile(f.ctx, f.admin, "", "", "saved meanwhile"); err != nil {
				t.Fatal(err)
			}
		}
		const password, next = "correct horse battery", "another good passphrase"
		for _, c := range []struct {
			name string
			do   func() error
		}{
			{"signing in", func() error { _, err := f.SignIn(f.ctx, "root", password, ""); return err }},
			{"changing a password", func() error { return f.ChangePassword(f.ctx, f.admin, password, next) }},
			{"turning 2FA off", func() error { return f.DisableTOTP(f.ctx, f.admin, next) }},
			{"creating an account", func() error { _, err := f.CreateUser(f.ctx, f.admin, "ana", password, "", false); return err }},
			{"accepting an invitation", func() error { _, err := f.RedeemInvitation(f.ctx, invite.Token, "jo", password); return err }},
			{"using a reset link", func() error { _, err := f.RedeemInvitation(f.ctx, reset.Token, "", next); return err }},
		} {
			if err := f.whileWaitingToHash(c.do, save); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
	})
}

func TestALinkUsedDuringHashingIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		marta := f.user("marta")
		before := f.passwordOf(marta.UserID)
		link, err := f.CreatePasswordReset(f.ctx, f.admin, marta.UserID)
		if err != nil {
			t.Fatal(err)
		}
		err = f.whileWaitingToHash(func() error {
			_, err := f.RedeemInvitation(f.ctx, link.Token, "", "a whole new passphrase")
			return err
		}, func() {
			f.inStore(func(tx *sql.Tx) error {
				l, err := store.OneTimeLinkByToken(f.ctx, tx, auth.HashToken(link.Token), f.Clock())
				if err != nil {
					return err
				}
				return store.UseOneTimeLink(f.ctx, tx, l.ID, f.Clock())
			})
		})
		requireCode(t, err, CodeNotFound)
		if f.passwordOf(marta.UserID) != before {
			t.Fatal("a link that was already used set a password")
		}
	})
}

func TestAUsernameTakenDuringHashingKeepsTheInvitation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		link, err := f.CreateInvitation(f.ctx, f.admin)
		if err != nil {
			t.Fatal(err)
		}
		redeem := func(username string) error {
			_, err := f.RedeemInvitation(f.ctx, link.Token, username, "a perfectly fine passphrase")
			return err
		}
		requireCode(t, f.whileWaitingToHash(func() error { return redeem("jo") }, func() {
			f.inStore(func(tx *sql.Tx) error {
				_, err := store.CreateUser(f.ctx, tx, store.User{Username: "Jo", PasswordHash: "x"})
				return err
			})
		}), CodeConflict)
		if err := redeem("joanna"); err != nil {
			t.Fatalf("the invitation was used up by a name that was taken: %v", err)
		}
	})
}

func TestAPasswordChangedDuringHashingIsNotOverwritten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		err := f.whileWaitingToHash(func() error {
			return f.ChangePassword(f.ctx, f.admin, "correct horse battery", "another good passphrase")
		}, func() {
			f.inStore(func(tx *sql.Tx) error {
				return store.SetPassword(f.ctx, tx, f.admin.UserID, "reset meanwhile")
			})
		})
		requireCode(t, err, CodeConflict)
		if got := f.passwordOf(f.admin.UserID); got != "reset meanwhile" {
			t.Fatalf("the newer password was replaced with %q", got)
		}
	})
}

func TestSigningInWithAPasswordThatJustChangedGivesNoSession(t *testing.T) {
	f := newFixture(t)
	clock, calls := f.Clock, 0
	f.Clock = func() int64 {
		if calls++; calls == 2 {
			f.inStore(func(tx *sql.Tx) error {
				return store.SetPassword(f.ctx, tx, f.admin.UserID, "changed meanwhile")
			})
		}
		return clock()
	}
	res, err := f.SignIn(f.ctx, "root", "correct horse battery", "")
	if calls < 2 || res.Token != "" {
		t.Fatalf("clock read %d times, token %q: a replaced password still opened a session", calls, res.Token)
	}
	requireCode(t, err, CodeConflict)
}

func TestSomeoneNoLongerAnAdministratorAfterHashingCreatesNoAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		err := f.whileWaitingToHash(func() error {
			_, err := f.CreateUser(f.ctx, f.admin, "ana", "correct horse battery", "", true)
			return err
		}, func() {
			f.inStore(func(tx *sql.Tx) error {
				return store.SetAdmin(f.ctx, tx, f.admin.UserID, false)
			})
		})
		requireCode(t, err, CodeForbidden)
	})
}

func TestOnlyOneSetupWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db, err := store.Open(filepath.Join(t.TempDir(), "campfire.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		f := &fixture{t: t, ctx: t.Context(), Service: New(db)}
		requireCode(t, f.whileWaitingToHash(func() error {
			_, err := f.Bootstrap(f.ctx, "second", "correct horse battery")
			return err
		}, func() {
			f.inStore(func(tx *sql.Tx) error {
				_, err := store.CreateUser(f.ctx, tx, store.User{Username: "first", PasswordHash: "x", IsAdmin: true})
				return err
			})
		}), CodeForbidden)
	})
}
