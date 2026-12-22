package sample

import (
	"testing"
	"time"
)

func TestTheClockIsFineEnough(t *testing.T) {
	steps, last := 0, clock()
	for begin := last; last-begin < 20*time.Millisecond; {
		if now := clock(); now > last {
			steps++
			last = now
		} else if now < last {
			t.Fatalf("went back from %v to %v", last, now)
		}
	}
	if steps < 2000 { // coarser than 10 microseconds
		t.Errorf("only %d steps in 20 ms", steps)
	}
	a, b := clock(), time.Now()
	time.Sleep(100 * time.Millisecond)
	if d := (clock() - a) - time.Since(b); d.Abs() > 32*time.Millisecond {
		t.Errorf("differs by %v from the ordinary clock", d)
	}
}
