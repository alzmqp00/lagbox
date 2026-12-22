package main

import (
	"strings"
	"testing"
	"time"
)

func TestClockMeansTheLastTime(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 15, 0, 0, time.UTC)
	for text, want := range map[string]time.Time{"09:10": now.Add(-5 * time.Minute), "14:32": time.Date(2026, 12, 21, 14, 32, 0, 0, time.UTC)} {
		if got, err := clock(text, now); err != nil || !got.Equal(want) {
			t.Errorf("%s is %v, want %v (%v)", text, got, want, err)
		}
	}
	if _, err := clock("yesterday", now); err == nil {
		t.Error("accepted nonsense")
	}
}

func TestMistakesAreExplained(t *testing.T) {
	for _, args := range [][]string{{"bakc"}, {"back", "soon"}, {"back", "-5m"}, {"at", "25:99"}} {
		if err := run(args, &strings.Builder{}); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	var out strings.Builder
	if err := run([]string{"help"}, &out); err != nil || !strings.Contains(out.String(), "lagbox back 10m") {
		t.Error(err, out.String())
	}
}

func TestDurationsReadWell(t *testing.T) {
	for d, want := range map[time.Duration]string{42 * time.Second: "40 seconds", 4 * time.Minute: "4 minutes", 3 * time.Hour: "3 hours"} {
		if got := lasting(d); got != want {
			t.Errorf("%v is %q, want %q", d, got, want)
		}
	}
}
