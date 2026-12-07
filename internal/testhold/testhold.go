// Package testhold stops a test's when command after its prepare (RFC
// §27.1, meanwhile): the test runs other steps while the command waits
// between its checks and its unit of work, then lets it go on. A command
// comes with the Reasonr-Test-Hold header naming the hold; the test waits
// for it by name (GET /_test/{tenant}/holds/{name}) and releases it (POST
// /_test/{tenant}/holds/{name}/release). Only a test mode server holds
// commands.
package testhold

import (
	"context"
	"sync"
	"time"
)

// Header names the hold of a command.
const Header = "Reasonr-Test-Hold"

// patience is how long a held command waits for its release: a test that
// died does not keep it forever.
const patience = 2 * time.Minute

// Registry holds the commands of a test mode server by name.
type Registry struct {
	mu sync.Mutex
	m  map[string]*entry
}

type entry struct {
	prepared, done, release chan struct{}
	prepOnce, relOnce       sync.Once
	finished, released      bool
}

// New returns an empty registry.
func New() *Registry { return &Registry{m: map[string]*entry{}} }

// get returns the hold name, made by whichever side comes first.
func (r *Registry) get(name string) *entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.m[name]
	if e == nil {
		e = &entry{prepared: make(chan struct{}), done: make(chan struct{}), release: make(chan struct{})}
		r.m[name] = e
	}
	return e
}

// Hook is the command's side: after is called when its prepare is done —
// it tells the test and waits for the release; done when the command has
// finished, prepared or not.
func (r *Registry) Hook(name string) (after func(ctx context.Context), done func()) {
	e := r.get(name)
	after = func(ctx context.Context) {
		e.prepOnce.Do(func() { close(e.prepared) })
		select {
		case <-e.release:
		case <-ctx.Done():
		case <-time.After(patience):
		}
	}
	done = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		close(e.done)
		e.finished = true
		if e.released {
			delete(r.m, name)
		}
	}
	return after, done
}

// Wait is the test's side: it waits until the command is prepared and
// held, or has finished without getting there (its prepare raised
// errors). The result is "prepared" or "done".
func (r *Registry) Wait(ctx context.Context, name string) (string, error) {
	e := r.get(name)
	select {
	case <-e.prepared:
		return "prepared", nil
	case <-e.done:
		return "done", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Release lets the held command go on to its unit of work.
func (r *Registry) Release(name string) {
	e := r.get(name)
	e.relOnce.Do(func() { close(e.release) })
	r.mu.Lock()
	defer r.mu.Unlock()
	e.released = true
	if e.finished {
		delete(r.m, name)
	}
}
