package auth

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

type visitor struct {
	name string
	turn *Turn
	err  error
	took time.Duration
}

type visitors struct {
	line *line
	done chan visitor
}

func newVisitors(free, room int) *visitors {
	return &visitors{line: &line{free: free, room: room, wait: 5 * time.Second},
		done: make(chan visitor, 100)}
}

func (v *visitors) arrive(ctx context.Context, source, name string) {
	start := time.Now()
	go func() {
		turn, err := v.line.take(WithSource(ctx, source))
		v.done <- visitor{name, turn, err, time.Since(start)}
	}()
	synctest.Wait()
}

func (v *visitors) names() []string {
	var out []string
	for len(v.done) > 0 {
		got := <-v.done
		out = append(out, got.name)
		if got.turn != nil {
			got.turn.Done()
		}
		synctest.Wait()
	}
	return out
}

func TestOnlySoManyPasswordsAreHashedAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVisitors(2, 10)
		for _, name := range []string{"a", "b", "c", "d"} {
			v.arrive(t.Context(), "flood", name)
		}
		if len(v.done) != 2 {
			t.Fatalf("%d of 4 got a turn at once, want 2", len(v.done))
		}
		first := <-v.done
		first.turn.Done()
		first.turn.Done()
		synctest.Wait()
		if len(v.done) != 2 {
			t.Fatalf("%d waiting after one finished, want the second and third", len(v.done))
		}
	})
}

func TestAFloodDoesNotKeepSomeoneElseWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVisitors(1, 4)
		for _, name := range []string{"f1", "f2", "f3", "f4", "f5"} {
			v.arrive(t.Context(), "flood", name)
		}
		v.arrive(t.Context(), "home", "person")
		if got, want := v.names(), []string{"f1", "f5", "f2", "person", "f3", "f4"}; !slices.Equal(got, want) {
			t.Fatalf("order %v, want %v: the newest of the flood makes room and the person is next but one", got, want)
		}
	})
}

func TestAFullLineRefusesTheSourceThatFilledIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVisitors(1, 2)
		for _, name := range []string{"f1", "f2", "f3"} {
			v.arrive(t.Context(), "flood", name)
		}
		held := <-v.done
		v.arrive(t.Context(), "flood", "f4")
		if got := <-v.done; got.name != "f4" || got.err != ErrBusy || got.took != 0 {
			t.Fatalf("%s got %v after %s, want f4 refused at once", got.name, got.err, got.took)
		}
		held.turn.Done()
	})
}

func TestWaitingEndsAfterAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVisitors(1, 10)
		v.arrive(t.Context(), "a", "slow")
		slow := <-v.done
		v.arrive(t.Context(), "b", "late")
		if got := <-v.done; got.err != ErrBusy || got.took != 5*time.Second {
			t.Fatalf("got %v after %s, want ErrBusy after 5s", got.err, got.took)
		}
		slow.turn.Done()
		v.arrive(t.Context(), "b", "next")
		if got := <-v.done; got.err != nil {
			t.Fatalf("the turn was lost: %v", got.err)
		}
	})
}

func TestAnAbandonedRequestGivesUpItsPlace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := newVisitors(1, 1)
		v.arrive(t.Context(), "a", "first")
		first := <-v.done
		ctx, leave := context.WithCancel(t.Context())
		v.arrive(ctx, "b", "gone")
		leave()
		if got := <-v.done; got.err != ErrBusy || got.took != 0 {
			t.Fatalf("got %v after %s, want to leave at once", got.err, got.took)
		}
		v.arrive(t.Context(), "b", "next")
		first.turn.Done()
		if got := <-v.done; got.name != "next" || got.err != nil {
			t.Fatalf("%s got %v, want the next one to have the place", got.name, got.err)
		}
	})
}
