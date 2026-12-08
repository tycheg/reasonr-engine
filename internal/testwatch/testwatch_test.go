package testwatch

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestJournal: a waiting reader gets an entry recorded later; a chosen
// identifier is taken once, by its type, command and actor only; a
// dropped tenant starts over.
func TestJournal(t *testing.T) {
	j := New()
	got := make(chan []Entry)
	go func() { got <- j.Wait(context.Background(), "t1", 0, 5*time.Second) }()
	time.Sleep(10 * time.Millisecond)
	j.Record("t1", Entry{Type: "Booking.Ride", Command: "Request", Actor: "Riders.Rider:r1"})
	if es := <-got; len(es) != 1 || es[0].Seq != 0 || es[0].Command != "Request" {
		t.Fatalf("waited: %+v", es)
	}
	j.Record("t1", Entry{Type: "Booking.Ride", Command: "Withdraw"})
	if es := j.Wait(context.Background(), "t1", 1, time.Millisecond); len(es) != 1 || es[0].Seq != 1 {
		t.Fatalf("from 1: %+v", es)
	}
	if es := j.Wait(context.Background(), "t1", 2, time.Millisecond); es != nil {
		t.Fatalf("nothing new: %+v", es)
	}

	j.Expect("t1", "Booking.Ride", "Request", "Riders.Rider:r1", json.RawMessage(`"ride-1"`))
	if id := j.Target("t1", "Booking.Ride", "Request", "Riders.Rider:r2"); id != nil {
		t.Fatalf("another actor's target: %s", id)
	}
	if id := j.Target("t1", "Booking.Ride", "Request", "Riders.Rider:r1"); string(id) != `"ride-1"` {
		t.Fatalf("the target: %s", id)
	}
	if id := j.Target("t1", "Booking.Ride", "Request", "Riders.Rider:r1"); id != nil {
		t.Fatalf("taken twice: %s", id)
	}

	j.Drop("t1")
	if es := j.Wait(context.Background(), "t1", 0, time.Millisecond); es != nil {
		t.Fatalf("a dropped tenant: %+v", es)
	}
}
