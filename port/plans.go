package port

import (
	"fmt"
	"slices"
)

// Plan is how a store builds an index (compiler plan 0026). The model
// says what an index is for by its annotations; the store's plans in
// engine.yaml choose how it is built.
type Plan struct {
	// Using is the access method: btree, hash or brin for an ordinary
	// index, gin for a text index on PostgreSQL; "" — the store's default.
	Using string
}

// Plans are a store's plans by key: an index's path (Dispatch.Unit.byCell)
// or an annotation (text, recent, Geo.near).
type Plans map[string]Plan

// ParsePlans reads the plans key of a store's settings:
//
//	plans:
//	  recent: { using: brin }
//	  Dispatch.Unit.byCell: { using: hash }
func ParsePlans(n *Node) (Plans, error) {
	pn := n.Get("plans")
	if pn == nil || pn.Kind == NodeNull {
		return nil, nil
	}
	if pn.Kind != NodeMap {
		return nil, fmt.Errorf("line %d: plans is a map: an index or an annotation → { using: … }", pn.Line)
	}
	out := Plans{}
	for i, key := range pn.Keys {
		v := pn.Values[i]
		if err := v.Only("using"); err != nil {
			return nil, fmt.Errorf("plans.%s: %w", key, err)
		}
		using, err := v.String("using", "")
		if err != nil {
			return nil, fmt.Errorf("plans.%s: %w", key, err)
		}
		out[key] = Plan{Using: using}
	}
	return out, nil
}

// For returns the plan of index ix of table t and the key that chose it:
// the index's own path first, then its annotations in order (text for a
// text index), then the table's; key "" is the store's default.
func (p Plans) For(t *Table, ix *Index) (Plan, string) {
	if len(p) == 0 {
		return Plan{}, ""
	}
	src := ix.Source
	if src == "" {
		src = ix.Name
	}
	keys := []string{t.Type + "." + src}
	if ix.Text {
		keys = append(keys, "text")
	}
	keys = append(keys, ix.Marks...)
	keys = append(keys, t.Marks...)
	for _, k := range keys {
		if pl, ok := p[k]; ok {
			return pl, k
		}
	}
	return Plan{}, ""
}

// Unused returns the keys of p that name no index and no annotation of
// the tables: a typo in engine.yaml.
func (p Plans) Unused(tables []Table) []string {
	used := map[string]bool{}
	for i := range tables {
		t := &tables[i]
		for j := range t.Indexes {
			if _, k := p.For(t, &t.Indexes[j]); k != "" {
				used[k] = true
			}
		}
	}
	var out []string
	for k := range p {
		if !used[k] {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}
