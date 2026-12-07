package testhold

import (
	"context"
	"testing"
	"time"
)

// TestHold: the test waits until the command is prepared, the command
// waits until the test releases it; a command that never got to its
// prepare (its errors) lets the test go on as done.
func TestHold(t *testing.T) {
	r := New()
	ctx := context.Background()
	after, done := r.Hook("a")
	went := make(chan struct{})
	go func() {
		after(ctx)
		close(went)
		done()
	}()
	if state, err := r.Wait(ctx, "a"); err != nil || state != "prepared" {
		t.Fatalf("Wait = %q, %v; expected prepared", state, err)
	}
	select {
	case <-went:
		t.Fatal("the command went on before the release")
	case <-time.After(20 * time.Millisecond):
	}
	r.Release("a")
	<-went
	time.Sleep(10 * time.Millisecond)
	r.mu.Lock()
	n := len(r.m)
	r.mu.Unlock()
	if n != 0 {
		t.Errorf("%d holds left after the release and the end", n)
	}

	_, done = r.Hook("b")
	done() // the prepare raised errors: no hold
	if state, err := r.Wait(ctx, "b"); err != nil || state != "done" {
		t.Fatalf("Wait = %q, %v; expected done", state, err)
	}
	r.Release("b")
}
