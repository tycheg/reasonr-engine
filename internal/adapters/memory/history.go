package memory

import (
	"context"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/internal/bus"
	"github.com/tycheg/reasonr-engine/kind"
	"github.com/tycheg/reasonr-engine/port"
)

var _ kind.History = (*Store)(nil)

// History reads an entity's events newest first (kind.History, compiler
// plan 0028) from the events the row keeps, so a query sees the events of
// units already committed. Personal arguments read as empty, as in the
// event log of PostgreSQL.
func (s *Store) History(_ context.Context, tenant port.Tenant, a *reasonr.Arena, t reasonr.TypeRef, id reasonr.Value, size int, cursor string) ([]reasonr.HistoryEntry, string, error) {
	before, err := kind.ParseHistoryCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, err := s.space(tenant)
	if err != nil {
		return nil, "", err
	}
	r, _, err := sp.row(a, t, id)
	if err != nil || r == nil {
		return nil, "", err
	}
	ti := sp.schema.Type(t)
	enc := bus.NewEncoder(sp.schema)
	var recs []port.EventRecord
	for i := len(r.events) - 1; i >= 0 && len(recs) <= size; i-- {
		ev := &r.events[i]
		if !before.Before(ev.Position, i) {
			continue
		}
		mi := &ti.Methods[ev.Name]
		args, err := sp.codec.DecodeFields(a, 0, mi.Params, ev.Args)
		if err != nil {
			return nil, "", err
		}
		rec, err := enc.Event(tenant, ev.Position, ev.At, a, t, id, &reasonr.Event{Name: ev.Name, Args: args})
		if err != nil {
			return nil, "", err
		}
		rec.Seq = i
		recs = append(recs, rec)
	}
	return kind.HistoryPage(recs, size)
}
