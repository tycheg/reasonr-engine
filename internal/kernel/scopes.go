package kernel

import (
	"context"
	"fmt"
	"time"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/internal/storekit"
	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

// scopes restricts what one call of an actor sees (compiler plan 0029). For
// each type the call reads, it runs the type's default scopes for the
// caller's actor type once, with the unrestricted env, and keeps the
// result: nothing, everything, or conditions with their constants.
type scopes struct {
	interp reasonr.Interpreter
	env    reasonr.Env // the unrestricted env the scope queries read with
	caller reasonr.Caller
	arena  *reasonr.Arena // holds the caller's subject
	now    time.Time
	consts *reasonr.Arena // the constants of the filters
	byType map[reasonr.TypeRef]*filter
}

// filter is the restriction of one type: deny, or conditions all rows match.
type filter struct {
	deny  bool
	conds []reasonr.Cond // values in scopes.consts
}

// newScopes returns the restriction of a call, or nil when the caller's
// actor type has no scopes.
func newScopes(interp reasonr.Interpreter, env reasonr.Env, caller reasonr.Caller, a *reasonr.Arena, now time.Time) *scopes {
	if caller.Kind != reasonr.CallerUser && caller.Kind != reasonr.CallerTest || caller.Actor == 0 {
		return nil
	}
	has := false
	for i := range interp.Schema().Scopes {
		if sc := &interp.Schema().Scopes[i]; sc.Actor == caller.Actor && sc.Default {
			has = true
		}
	}
	if !has {
		return nil
	}
	return &scopes{interp: interp, env: env, caller: caller, arena: a, now: now, byType: map[reasonr.TypeRef]*filter{}}
}

// of returns the filter of type t, or nil when t is not restricted.
func (s *scopes) of(ctx context.Context, t reasonr.TypeRef) (*filter, error) {
	if f, ok := s.byType[t]; ok {
		return f, nil
	}
	var f *filter
	for _, sc := range s.interp.Schema().ScopesFor(s.caller.Actor, t) {
		if !sc.Default {
			continue // granted scopes come with configurable roles
		}
		if f == nil {
			f = &filter{}
		}
		if err := s.run(ctx, sc, f); err != nil {
			return nil, err
		}
	}
	s.byType[t] = f
	return f, nil
}

// run runs a scope's query and joins its result to f with &&.
func (s *scopes) run(ctx context.Context, sc *reasonr.ScopeInfo, f *filter) error {
	a := s.arena
	args := a.End(reasonr.KindRecord, 0, a.Mark()).Record()
	caller := s.caller
	caller.Kind = reasonr.CallerMigration // the scope's query is private: no access check; me is the caller
	out, err := s.interp.Query(ctx, reasonr.QueryCall{Type: sc.Type, Query: sc.Query, Args: args, Arena: a, Caller: caller, Now: s.now}, s.env)
	if err != nil {
		return fmt.Errorf("scope %s: %w", sc.Name, err)
	}
	defer out.Release()
	if len(out.Errors) > 0 || out.Result.Kind != reasonr.KindRecord {
		f.deny = true
		return nil
	}
	if s.consts == nil {
		s.consts = reasonr.NewArena()
	}
	vals := out.Arena.Elems(out.Result)
	switch vals[0].Int() {
	case reasonr.ScopeAll:
	case reasonr.ScopeFilter:
		for _, c := range sc.Conds {
			v := vals[c.Const+1]
			if v.Kind == reasonr.KindNone && c.Op == reasonr.OpIn {
				v = s.consts.End(reasonr.KindSet, 0, s.consts.Mark())
			} else {
				v = s.consts.Copy(out.Arena, v)
			}
			f.conds = append(f.conds, reasonr.Cond{Field: c.Field, Op: c.Op, Value: v})
		}
	default:
		f.deny = true
	}
	return nil
}

// where returns the conditions of f with their values copied into a.
func (s *scopes) where(f *filter, a *reasonr.Arena) []reasonr.Cond {
	out := make([]reasonr.Cond, len(f.conds))
	for i, c := range f.conds {
		c.Value = a.Copy(s.consts, c.Value)
		out[i] = c
	}
	return out
}

// visible reports whether a record of type t in arena a passes the filter.
func (s *scopes) visible(ctx context.Context, a *reasonr.Arena, t reasonr.TypeRef, state reasonr.Record, id reasonr.Value) (bool, error) {
	f, err := s.of(ctx, t)
	if err != nil || f == nil {
		return err == nil, err
	}
	if f.deny {
		return false, nil
	}
	return storekit.Matches(a, state.Value(), id, a, s.where(f, a)), nil
}

// scopedEnv is the env of a call restricted by scopes: searches get the
// filter's conditions, a record outside the filter does not exist.
type scopedEnv struct {
	reasonr.Env
	s *scopes
}

func (e *scopedEnv) Find(ctx context.Context, a *reasonr.Arena, q *reasonr.FindSpec) (reasonr.Rows, error) {
	f, err := e.s.of(ctx, q.Type)
	if err != nil {
		return reasonr.Rows{}, err
	}
	if f == nil {
		return e.Env.Find(ctx, a, q)
	}
	if f.deny {
		return reasonr.Rows{Records: a.End(reasonr.KindList, 0, a.Mark()), Next: reasonr.None}, nil
	}
	sq := *q
	sq.Where = append(append([]reasonr.Cond(nil), q.Where...), e.s.where(f, a)...)
	return e.Env.Find(ctx, a, &sq)
}

func (e *scopedEnv) Load(ctx context.Context, a *reasonr.Arena, t reasonr.TypeRef, id reasonr.Value) (reasonr.Record, uint64, bool, error) {
	state, version, exists, err := e.Env.Load(ctx, a, t, id)
	if err != nil || !exists {
		return state, version, exists, err
	}
	ok, err := e.s.visible(ctx, a, t, state, id)
	if err != nil {
		return state, 0, false, err
	}
	if !ok {
		return state, 0, false, nil
	}
	return state, version, true, nil
}

// History is the history of a visible record only.
func (e *scopedEnv) History(ctx context.Context, a *reasonr.Arena, t reasonr.TypeRef, id reasonr.Value, size int, cursor string) ([]reasonr.HistoryEntry, string, error) {
	h, ok := e.Env.(reasonr.HistoryEnv)
	if !ok {
		return nil, "", fmt.Errorf("history: the env keeps no history")
	}
	if _, _, exists, err := e.Load(ctx, a, t, id); err != nil || !exists {
		return nil, "", err
	}
	return h.History(ctx, a, t, id, size, cursor)
}

// scoped checks a command against the caller's scopes on its entity (plan
// 0029): a command on an existing record outside the filter is forbidden.
// It returns nil when the command may run.
func (k *Kernel) scoped(ctx context.Context, interp reasonr.Interpreter, tenant port.Tenant, call reasonr.CommandCall) (*kind.CommandResult, error) {
	e := &env{k: k, tenant: tenant, schema: interp.Schema()}
	s := newScopes(interp, e, call.Caller, call.Arena, call.Now)
	if s == nil || call.Event {
		return nil, nil
	}
	if f, err := s.of(ctx, call.Entity); err != nil || f == nil {
		return nil, err
	}
	a := reasonr.GetArena()
	state, _, exists, err := e.Load(ctx, a, call.Entity, a.Copy(call.Arena, call.ID))
	if err != nil || !exists {
		reasonr.PutArena(a)
		return nil, err
	}
	ok, err := s.visible(ctx, a, call.Entity, state, a.Copy(call.Arena, call.ID))
	if err != nil || ok {
		reasonr.PutArena(a)
		return nil, err
	}
	reasonr.PutArena(a)
	return forbidden(), nil
}

// forbidden is the response of a call the admission rejects.
func forbidden() *kind.CommandResult {
	a := reasonr.GetArena()
	return &kind.CommandResult{Arena: a, ID: reasonr.None, Errors: []reasonr.BusinessError{{Name: "forbidden", Args: a.Record(0)}}}
}

// Admit is the admission check of a command before it runs (compiler plan
// 0029): the caller's scopes on the command's entity. A kind that runs
// commands outside the kernel calls it first; a non-nil result is the
// command's response (forbidden), and the command does not run.
func (k *Kernel) Admit(ctx context.Context, req *kind.CommandRequest) (*kind.CommandResult, error) {
	interp, err := k.cfg.Programs.Interpreter(req.Tenant)
	if err != nil {
		return nil, err
	}
	call := req.Call
	call.Caller.Tenant = string(req.Tenant)
	call.Now = k.clock.Now(req.Tenant).Add(port.Offset(ctx))
	if ok, err := k.permitted(ctx, interp, req.Tenant, call.Caller, call.Arena, call.Now, call.Entity, call.Command); err != nil {
		return nil, err
	} else if !ok {
		return forbidden(), nil
	}
	if call.ID.Kind != reasonr.KindNone {
		if res, err := k.scoped(ctx, interp, req.Tenant, call); res != nil || err != nil {
			return res, err
		}
	}
	// prepare (plan 0026): its result goes into the request, so the command
	// and its journal entry carry the prepared values.
	if res, err := k.prepare(ctx, interp, req.Tenant, &call); res != nil || err != nil {
		return res, err
	}
	req.Call.Args = call.Args
	return nil, nil
}

var _ kind.Admitter = (*Kernel)(nil)
