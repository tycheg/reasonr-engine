package storekit

import "testing"

// TestTextMatches: words by prefix, case and accents ignored (plan 0026).
func TestTextMatches(t *testing.T) {
	for _, c := range []struct {
		text, term string
		want       bool
	}{
		{"Café Olé, Congress Ave", "cong", true},
		{"Café Olé, Congress Ave", "CAFE ole", true},
		{"Straße 5", "strasse", true},
		{"Congress Bridge", "bridge cong", true},
		{"Congress Bridge", "ridge", false},
		{"Main Street", "", true},
		{"", "a", false},
	} {
		if got := TextMatches(c.text, c.term); got != c.want {
			t.Errorf("TextMatches(%q, %q) = %v", c.text, c.term, got)
		}
	}
}
