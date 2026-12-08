package manual

import (
	"strings"
	"testing"
	"time"

	"github.com/tycheg/reasonr-engine/internal/testrun"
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

// TestNotes: the notes count the verdicts, list each test in the table,
// and give a failed test its failed checks and the steps' comments; a
// skipped test has a row only.
func TestNotes(t *testing.T) {
	at := time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC)
	md := notesText([]noted{
		{model: "base", name: "A | B", m: &testrun.Manual{Note: "fine"}, at: at},
		{model: "base", name: "Fails", failed: true, failures: []string{"no notification x"}, at: at,
			m: &testrun.Manual{Note: "the map is slow", Steps: []testrun.ManualStep{
				{Section: "when", Step: "Ride.Request", By: "person", Place: "Rider.Home:Ride.Request", Warning: "done with other values: note", Comment: "two lines\nof it"}}}},
		{model: "lonestar", name: "Skipped", m: &testrun.Manual{Skipped: true}, at: at},
	})
	for _, want := range []string{"# Manual test run, 2026-12-08 12:30", "1 passed, 1 failed, 1 skipped.",
		"| A \\| B | base | passed | fine |", "| Skipped | lonestar | skipped |  |", "## Fails — failed", "**The tester:** the map is slow",
		"- no notification x", "- when `Ride.Request` — by the person at `Rider.Home:Ride.Request` — done with other values: note",
		"  > two lines\n  > of it"} {
		if !strings.Contains(md, want) {
			t.Errorf("no %q in:\n%s", want, md)
		}
	}
	if strings.Contains(md, "## Skipped") {
		t.Errorf("a skipped test has a section:\n%s", md)
	}
}
