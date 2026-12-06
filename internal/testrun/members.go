package testrun

import (
	"strings"
	"sync"

	reasonr "github.com/tycheg/reasonr-compiler"
	"github.com/tycheg/reasonr-engine/internal/adapters/memory"
)

// members collects the coverage of the model (--coverage model): the
// public commands and queries the tests' steps called and the errors they
// expected (reasonr.TestResult.Touched), and the events the units of work
// raised, read from the entity journals of a test's in-memory store.
type members struct {
	mu      sync.Mutex
	touched map[string]bool // Type.member
	raised  map[string]bool // Type.event
}

func newMembers() *members {
	return &members{touched: map[string]bool{}, raised: map[string]bool{}}
}

// touch records the members a test touched.
func (m *members) touch(s *reasonr.Schema, ts []reasonr.Touch) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range ts {
		if ti := s.Type(t.Type); ti != nil {
			m.touched[ti.Name+"."+t.Name] = true
		}
	}
}

// collect records the events in the entity journals of a test's engine.
func (m *members) collect(e *memory.Engine) {
	st, ok := e.Store().(*memory.Store)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = st.EachEvent(memory.Tenant, func(ti *reasonr.TypeInfo, mi *reasonr.MethodInfo, _ *reasonr.Arena, _ reasonr.Record) {
		m.raised[ti.Name+"."+mi.Name] = true
	})
}

// uncovered lists, in declaration order, the public commands and queries
// no test calls, the events no test raises and the errors no test
// expects; the members of external systems and the events the compiler
// generates (_…) are not counted.
func (m *members) uncovered(s *reasonr.Schema) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []string{}
	for i := range s.Types {
		ti := &s.Types[i]
		if ti.Kind == reasonr.TypeExternal {
			continue
		}
		for j := range ti.Methods {
			mi := &ti.Methods[j]
			key := ti.Name + "." + mi.Name
			switch {
			case mi.Kind == reasonr.MethodCommand && mi.Public && !m.touched[key]:
				out = append(out, "command "+key+": no test calls it")
			case mi.Kind == reasonr.MethodQuery && mi.Public && !m.touched[key]:
				out = append(out, "query "+key+": no test calls it")
			case mi.Kind == reasonr.MethodEvent && !strings.HasPrefix(mi.Name, "_") && !m.raised[key]:
				out = append(out, "event "+key+": no test raises it")
			case mi.Kind == reasonr.MethodError && !m.touched[key]:
				out = append(out, "error "+key+": no test expects it")
			}
		}
	}
	return out
}
