package stream

import (
	"testing"
	"time"
)

func TestPublishReachesEverySubscriber(t *testing.T) {
	bus := NewBus()
	a, _, cancelA := bus.Subscribe()
	b, _, cancelB := bus.Subscribe()
	defer cancelA()
	defer cancelB()

	bus.Publish(Notification{Seq: 7, Kind: "item.created", Identifier: "SOL-1", TeamID: 1})
	for i, ch := range []<-chan Notification{a, b} {
		select {
		case n := <-ch:
			if n.Seq != 7 || n.Identifier != "SOL-1" {
				t.Fatalf("subscriber %d got %+v", i, n)
			}
		case <-time.After(time.Second):
			t.Fatalf("subscriber %d got nothing", i)
		}
	}
}

func TestCancelStopsDelivery(t *testing.T) {
	bus := NewBus()
	ch, _, cancel := bus.Subscribe()
	cancel()
	if bus.Subscribers() != 0 {
		t.Fatal("the subscriber was not removed")
	}
	bus.Publish(Notification{Seq: 1})
	select {
	case n, ok := <-ch:
		if ok {
			t.Fatalf("a cancelled subscriber received %+v", n)
		}
	default:
	}
	cancel()
}

func TestCloseEndsEverySubscription(t *testing.T) {
	bus := NewBus()
	before, _, cancel := bus.Subscribe()
	bus.Publish(Notification{Seq: 1})
	bus.Close()
	after, _, _ := bus.Subscribe()
	bus.Publish(Notification{Seq: 2})
	if n, ok := <-before; !ok || n.Seq != 1 {
		t.Fatalf("what was published before the close was lost: %+v", n)
	}
	for when, ch := range map[string]<-chan Notification{"before": before, "after": after} {
		if n, ok := <-ch; ok {
			t.Errorf("a subscriber from %s the close received %+v", when, n)
		}
	}
	cancel()
}

func TestASlowSubscriberIsResetRatherThanSkipped(t *testing.T) {
	bus := NewBus()
	ch, reset, cancel := bus.Subscribe()
	defer cancel()

	for i := 0; i < queue+50; i++ {
		bus.Publish(Notification{Seq: int64(i + 1)})
	}
	select {
	case <-reset:
	default:
		t.Fatal("an overrun subscriber was not told to reset")
	}
	var last int64
	for {
		select {
		case n := <-ch:
			if n.Seq != last+1 {
				t.Fatalf("delivered %d after %d: the queue dropped from the middle", n.Seq, last)
			}
			last = n.Seq
			continue
		default:
		}
		break
	}
	if last == 0 {
		t.Fatal("nothing was delivered at all")
	}
	bus.Publish(Notification{Seq: 9999})
	select {
	case n := <-ch:
		t.Fatalf("an overrun subscriber kept receiving: %+v", n)
	default:
	}
}
