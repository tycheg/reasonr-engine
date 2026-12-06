package kind

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	reasonr "github.com/tycheg/reasonr-compiler"

	"github.com/tycheg/reasonr-engine/port"
)

// History is a store that reads an entity's event history (compiler plan
// 0028): the engine's reasonr.HistoryEnv delegates to it.
type History interface {
	History(ctx context.Context, tenant port.Tenant, a *reasonr.Arena, t reasonr.TypeRef, id reasonr.Value, size int, cursor string) ([]reasonr.HistoryEntry, string, error)
}

// EventLog is the event store (events:) the kernel reads entity histories
// from: the effect stream writes a unit's events there after its commit,
// and Reached reports whether the events of every unit up to the position
// after are written, so a query with After waits for it — the caller sees
// its own events.
type EventLog interface {
	History
	Reached(ctx context.Context, tenant port.Tenant, after port.Position) (bool, error)
}

// EventsConsumer is the effect stream consumer that writes the event store:
// its cursor is the position up to which the events are written.
const EventsConsumer = "events"

// ProjectionsConsumer is the effect stream consumer that writes the
// asynchronous projections of a store: its cursor is the position up to
// which they are applied, for every tenant.
func ProjectionsConsumer(store string) string { return "projections:" + store }

// ParseHistoryCursor parses a cursor of HistoryPage; "" is the newest end.
func ParseHistoryCursor(s string) (port.HistoryCursor, error) {
	if s == "" {
		return port.HistoryCursor{}, nil
	}
	p, q, ok := strings.Cut(s, ".")
	pos, err1 := strconv.ParseUint(p, 10, 64)
	seq, err2 := strconv.Atoi(q)
	if !ok || err1 != nil || err2 != nil || pos == 0 || seq < 0 {
		return port.HistoryCursor{}, fmt.Errorf("invalid history cursor %q", s)
	}
	return port.HistoryCursor{Position: port.Position(pos), Seq: seq}, nil
}

// HistoryPage turns event records, newest first, into history entries: at
// most size of them, and the cursor of the next page ("" when recs has no
// more than size records — the caller reads size+1 to know).
func HistoryPage(recs []port.EventRecord, size int) ([]reasonr.HistoryEntry, string, error) {
	next := ""
	if len(recs) > size {
		recs = recs[:size]
		last := recs[size-1]
		next = strconv.FormatUint(uint64(last.Position), 10) + "." + strconv.Itoa(last.Seq)
	}
	out := make([]reasonr.HistoryEntry, len(recs))
	for i, r := range recs {
		args, err := historyArgs(r.Args)
		if err != nil {
			return nil, "", fmt.Errorf("history: %s.%s: %w", r.Type, r.Name, err)
		}
		out[i] = reasonr.HistoryEntry{Event: r.Name, At: r.At, Args: args}
	}
	return out, next, nil
}

// historyArgs reads the arguments of an event in their JSON order: a string
// as it is, null (a personal argument) as empty, other values as JSON.
func historyArgs(data []byte) ([]reasonr.HistoryArg, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("arguments are not an object")
	}
	var out []reasonr.HistoryArg
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, _ := t.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		v := string(raw)
		switch {
		case v == "null":
			v = ""
		case strings.HasPrefix(v, `"`):
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, err
			}
			v = s
		}
		out = append(out, reasonr.HistoryArg{Name: name, Value: v})
	}
	return out, nil
}
