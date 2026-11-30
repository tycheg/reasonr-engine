package kernel

import (
	"context"
	"errors"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

// files checks the file arguments of a command (compiler plan 0028): each is
// a file of the tenant's store, and its value becomes the stored one, so a
// client cannot claim another name, type or size. A test's files have no
// content and pass as they are.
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
	for i := range mi.Params {
		p := &mi.Params[i]
		if i >= len(vals) || p.Type.Format != reasonr.FormatFile || vals[i].Kind != reasonr.KindString {
			continue
		}
		f, ok := reasonr.ParseFile(a.Text(vals[i]))
		stored, err := k.cfg.Files.Stat(ctx, tenant, f.ID)
		if !ok || errors.Is(err, kind.ErrNoFile) {
			ra := reasonr.GetArena()
			return &kind.CommandResult{Arena: ra, ID: reasonr.None, Errors: []reasonr.BusinessError{
				{Name: "invalidArgument", Args: ra.Record(0, ra.String(p.Name), ra.String("file"))}}}, nil
		}
		if err != nil {
			return nil, err
		}
		out[i] = a.String(reasonr.FileValue(stored.ID, stored.Media, stored.Size, stored.Name))
		changed = true
	}
	if changed {
		call.Args = a.Record(0, out...)
	}
	return nil, nil
}
