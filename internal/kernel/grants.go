package kernel

import (
	"context"
	"time"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/internal/acting"
	"github.com/tycheg/reasonr-engine/port"
)

// permitted checks a call of a configurable actor (compiler plan 0029): a
// public method is admitted when the actor's effective permissions, which
// its grants query gives, hold its path or a group with it. The access in
// parentheses is checked by the interpreter as for any actor. A caller that
// acts as the configurable actor through an ACL (actor Employee =
// Auth.User) is checked as that actor.
func (k *Kernel) permitted(ctx context.Context, interp reasonr.Interpreter, tenant port.Tenant, caller reasonr.Caller, a *reasonr.Arena,
	now time.Time, t reasonr.TypeRef, m reasonr.MethodRef) (bool, error) {
	if caller.Kind != reasonr.CallerUser && caller.Kind != reasonr.CallerTest || caller.Actor == 0 {
		return true, nil
	}
	s := interp.Schema()
	ti := s.Type(t)
	if ti == nil || int(m) >= len(ti.Methods) || !ti.Methods[m].Public {
		return true, nil
	}
	caller = acting.As(s, caller, ti, &ti.Methods[m])
	g, err := k.grantsOf(ctx, interp, &env{k: k, tenant: tenant, schema: s}, tenant, caller, a, now)
	if err != nil || g == nil {
		return g == nil && err == nil, err
	}
	return s.Permits(g.perms, ti, &ti.Methods[m]), nil
}

// actingFor is the caller of method m of type t as the actor it acts as
// through an ACL (package acting): scopes and permissions are those of
// that actor.
func actingFor(s *reasonr.Schema, caller reasonr.Caller, t reasonr.TypeRef, m reasonr.MethodRef) reasonr.Caller {
	ti := s.Type(t)
	if ti == nil || int(m) >= len(ti.Methods) {
		return caller
	}
	return acting.As(s, caller, ti, &ti.Methods[m])
}
