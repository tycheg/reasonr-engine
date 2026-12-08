package manual

import (
	"testing"
	"time"
)

// TestDiffers: only the arguments the test gives count, in any order; a
// value entered otherwise is named.
func TestDiffers(t *testing.T) {
	if w := differs([]byte(`{"a":"x","b":2}`), []byte(`{"b":2,"a":"x","c":null}`)); w != "" {
		t.Errorf("the same values: %q", w)
	}
	if w := differs([]byte(`{"a":"x","b":2}`), []byte(`{"a":"y","b":3}`)); w != "done with other values: a, b" {
		t.Errorf("other values: %q", w)
	}
}

// TestShort: a clock step reads as the test writes it.
func TestShort(t *testing.T) {
	for d, want := range map[time.Duration]string{5 * time.Minute: "5m", 90 * time.Minute: "1h30m", 2 * time.Hour: "2h", 31 * time.Second: "31s"} {
		if got := short(d); got != want {
			t.Errorf("%s: %s", d, got)
		}
	}
}
