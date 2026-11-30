package kernel

import (
	"context"
	"time"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/port"
)

// permitted checks a call of a configurable actor (compiler plan 0029): a
// public method is admitted when its name ("Context.Type.Method") is in the
// actor's effective permissions, which the actor's grants query gives. The
// access in parentheses is checked by the interpreter as for any actor.
func (k *Kernel) permitted(ctx context.Context, interp reasonr.Interpreter, tenant port.Tenant, caller reasonr.Caller, a *reasonr.Arena,
	now time.Time, t reasonr.TypeRef, m reasonr.MethodRef) (bool, error) {
	if caller.Kind != reasonr.CallerUser && caller.Kind != reasonr.CallerTest || caller.Actor == 0 {
		return true, nil
	}
	s := interp.Schema()
	at := s.Type(caller.Actor)
	ti := s.Type(t)
	if at == nil || at.Grants == "" || ti == nil || int(m) >= len(ti.Methods) || !ti.Methods[m].Public {
		return true, nil
	}
	q := at.Method(at.Grants)
	if q == nil {
		return false, nil
	}
	args := a.Record(0, caller.Subject)
	c := caller
	c.Kind = reasonr.CallerMigration // the grants query is private
	out, err := interp.Query(ctx, reasonr.QueryCall{Type: caller.Actor, Query: q.Ref, Args: args, Arena: a, Caller: c, Now: now},
		&env{k: k, tenant: tenant, schema: s})
	if err != nil {
		return false, err
	}
	defer out.Release()
	if len(out.Errors) > 0 || out.Result.Kind != reasonr.KindRecord {
		return false, nil
	}
	vt := s.Type(out.Result.Type)
	if vt == nil {
		return false, nil
	}
	f := vt.Field("permissions")
	if f == nil {
		return false, nil
	}
	want := ti.Name + "." + ti.Methods[m].Name
	for _, p := range out.Arena.Elems(out.Arena.Elems(out.Result)[f.Ref]) {
		if out.Arena.Text(p) == want {
			return true, nil
		}
	}
	return false, nil
}
