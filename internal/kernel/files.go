package kernel

import (
	"context"
	"errors"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

// files checks the file arguments of a command (compiler plan 0028), alone
// or in a list: each is a file of the tenant's store, and its value becomes
// the stored one, so a client cannot claim another name, type or size. A
// test's files have no content and pass as they are: from the test runner,
// and through the API of a test mode engine, whose store knows them.
func (k *Kernel) files(ctx context.Context, interp reasonr.Interpreter, tenant port.Tenant, call *reasonr.CommandCall) (*kind.CommandResult, error) {
	if k.cfg.Files == nil || call.Caller.Kind == reasonr.CallerTest || call.Event {
		return nil, nil
	}
	ti := interp.Schema().Type(call.Entity)
	if ti == nil || int(call.Command) >= len(ti.Methods) {
		return nil, nil
	}
	mi := &ti.Methods[call.Command]
	a := call.Arena
	vals := a.Elems(call.Args.Value())
	changed := false
	out := make([]reasonr.Value, len(vals))
	copy(out, vals)
	refused := func(name string) *kind.CommandResult {
		ra := reasonr.GetArena()
		return &kind.CommandResult{Arena: ra, ID: reasonr.None, Errors: []reasonr.BusinessError{
			{Name: "invalidArgument", Args: ra.Record(0, ra.String(name), ra.String("file"))}}}
	}
	// stored is the store's value of a file argument; false — no such file.
	stored := func(v reasonr.Value) (reasonr.Value, bool, error) {
		f, ok := reasonr.ParseFile(a.Text(v))
		st, err := k.cfg.Files.Stat(ctx, tenant, f.ID)
		if ok && errors.Is(err, kind.ErrTestFile) {
			return v, true, nil // a test's file of a test mode engine
		}
		if !ok || errors.Is(err, kind.ErrNoFile) {
			return reasonr.None, false, nil
		}
		if err != nil {
			return reasonr.None, false, err
		}
		return a.String(reasonr.FileValue(st.ID, st.Media, st.Size, st.Name)), true, nil
	}
	for i := range mi.Params {
		p := &mi.Params[i]
		if i >= len(vals) {
			continue
		}
		switch {
		case p.Type.Format == reasonr.FormatFile && vals[i].Kind == reasonr.KindString:
			v, ok, err := stored(vals[i])
			if err != nil {
				return nil, err
			}
			if !ok {
				return refused(p.Name), nil
			}
			out[i] = v
			changed = true
		case p.Type.Kind == reasonr.KindList && p.Type.Elem != nil && p.Type.Elem.Format == reasonr.FormatFile && vals[i].Kind == reasonr.KindList:
			elems := a.Elems(vals[i])
			files := make([]reasonr.Value, len(elems))
			for j, e := range elems {
				if e.Kind != reasonr.KindString {
					return refused(p.Name), nil
				}
				v, ok, err := stored(e)
				if err != nil {
					return nil, err
				}
				if !ok {
					return refused(p.Name), nil
				}
				files[j] = v
			}
			out[i] = a.List(files...)
			changed = true
		}
	}
	if changed {
		call.Args = a.Record(0, out...)
	}
	return nil, nil
}
