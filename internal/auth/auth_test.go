package auth

import (
	"testing"
	"time"

	"github.com/33313/campfire/internal/require"
)

func TestPasswordRoundTrip(t *testing.T) {
	turn := new(Turn)
	hash, err := turn.Hash("correct horse battery staple")
	require.NoError(t, err)
	ok, err := turn.Verify(hash, "correct horse battery staple")
	if err != nil || !ok {
		t.Fatalf("correct password rejected: ok=%v err=%v", ok, err)
	}
	ok, err = turn.Verify(hash, "correct horse battery stapl")
	if err != nil || ok {
		t.Fatalf("wrong password accepted: ok=%v err=%v", ok, err)
	}
}

func TestPasswordHashesAreSalted(t *testing.T) {
	a, _ := new(Turn).Hash("same")
	b, _ := new(Turn).Hash("same")
	if a == b {
		t.Fatal("two hashes of one password are identical: the salt is not random")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	for _, bad := range []string{"", "plaintext", "$argon2id$v=19$m=1$salt"} {
		if _, err := new(Turn).Verify(bad, "x"); err != ErrBadHash {
			t.Fatalf("Verify(%q): err = %v, want ErrBadHash", bad, err)
		}
	}
}

func TestTOTPMatchesRFCVector(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	got, err := TOTPCode(secret, time.Unix(59, 0))
	require.NoError(t, err)
	if got != "287082" {
		t.Fatalf("TOTPCode at t=59 = %s, want 287082", got)
	}
}

func TestMatchTOTPFindsTheStepOfNeighbouringCodesOnly(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	issued := time.Unix(1_800_000_000, 0)
	code, _ := TOTPCode(secret, issued)
	for seconds, want := range map[time.Duration]bool{
		-31: false, -30: true, -1: true, 0: true, 29: true, 30: true, 59: true, 60: false, 300: false,
	} {
		step, ok := MatchTOTP(secret, code, issued.Add(seconds*time.Second))
		if ok != want || ok && step != 60_000_000 {
			t.Errorf("%d seconds after its step began: accepted %v as step %d, want %v as step 60000000",
				seconds, ok, step, want)
		}
	}
}
