// Package testwatch keeps, per tenant of a test mode server, the commands
// people did through the apps' places, for the manual test driver
// (plan 0036): a test's step done by hand is ticked when its command, by
// its actor, comes here. It also holds the identifiers a test chose for
// the entities its steps create: an app's create command in the tenant
// takes the one waiting for its type, command and actor, so the later
// steps about the entity find it.
package testwatch

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// Entry is a command a place sent in a tenant and what the engine answered.
type Entry struct {
	// Seq numbers the tenant's entries from 0.
	Seq    int    `json:"seq"`
	App    string `json:"app"`
	Screen string `json:"screen"`
	Node   int    `json:"node"`
	// Type and Command name the method: Booking.Ride and Request.
	Type    string `json:"type"`
	Command string `json:"command"`
	// Actor is the caller's actor as Type:id; "" — a caller by roles only.
	Actor string          `json:"actor"`
	ID    json.RawMessage `json:"id"`
	Args  json.RawMessage `json:"args"`
	// Status and Response are the HTTP answer: accepted or rejected with
	// errors, the notifications to the initiator.
	Status   int             `json:"status"`
	Response json.RawMessage `json:"response"`
	At       time.Time       `json:"at"`
}

// Journal is the entries and the chosen identifiers of the tenants.
type Journal struct {
	mu      sync.Mutex
	tenants map[string]*tenant
}

type tenant struct {
	entries []Entry
	targets map[target]json.RawMessage
	wake    chan struct{} // closed and renewed on each entry
}

type target struct{ typ, command, actor string }

// New returns an empty journal.
func New() *Journal { return &Journal{tenants: map[string]*tenant{}} }

func (j *Journal) get(t string) *tenant {
	tn := j.tenants[t]
	if tn == nil {
		tn = &tenant{targets: map[target]json.RawMessage{}, wake: make(chan struct{})}
		j.tenants[t] = tn
	}
	return tn
}

// Expect sets the identifier the next create command typ.command by actor
// in tenant t takes; a nil id forgets it.
func (j *Journal) Expect(t, typ, command, actor string, id json.RawMessage) {
	j.mu.Lock()
	defer j.mu.Unlock()
	k := target{typ, command, actor}
	if id == nil {
		delete(j.get(t).targets, k)
		return
	}
	j.get(t).targets[k] = id
}

// Target is the identifier a test chose for a create command, taken once;
// nil — none, the engine issues one.
func (j *Journal) Target(t, typ, command, actor string) json.RawMessage {
	j.mu.Lock()
	defer j.mu.Unlock()
	tn := j.tenants[t]
	if tn == nil {
		return nil
	}
	k := target{typ, command, actor}
	id := tn.targets[k]
	delete(tn.targets, k)
	return id
}

// Record adds a command a place sent.
func (j *Journal) Record(t string, e Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	tn := j.get(t)
	e.Seq = len(tn.entries)
	tn.entries = append(tn.entries, e)
	close(tn.wake)
	tn.wake = make(chan struct{})
}

// Wait returns the entries of tenant t from number from, waiting up to
// wait for one when there are none yet.
func (j *Journal) Wait(ctx context.Context, t string, from int, wait time.Duration) []Entry {
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		j.mu.Lock()
		tn := j.get(t)
		if from < len(tn.entries) {
			out := append([]Entry(nil), tn.entries[max(from, 0):]...)
			j.mu.Unlock()
			return out
		}
		wake := tn.wake
		j.mu.Unlock()
		select {
		case <-wake:
		case <-deadline.C:
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

// Drop forgets a tenant.
func (j *Journal) Drop(t string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if tn := j.tenants[t]; tn != nil {
		close(tn.wake)
	}
	delete(j.tenants, t)
}
