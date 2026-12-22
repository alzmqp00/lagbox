package sample

import (
	"testing"
	"time"
)

func TestWorkTakesItsTime(t *testing.T) {
	if System == "macOS" {
		t.Skip("not measured there yet")
	}
	best := time.Hour
	for range 5 { // the other tests may be in the way
		best = min(best, work(5*time.Millisecond))
	}
	if best < 4900*time.Microsecond || best > 15*time.Millisecond {
		t.Errorf("5 ms of work took %v", best)
	}
}
