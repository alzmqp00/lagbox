package sample

import (
	"testing"
	"time"
)

func TestLateness(t *testing.T) {
	l := watchLateness()
	defer close(l.stop)
	time.Sleep(5 * nap)
	if got := l.take(); got <= 0 || got > 50*time.Millisecond {
		t.Errorf("a turn came %v late", got)
	}
	if got := l.take(); got != 0 {
		t.Errorf("%v without a nap in between", got)
	}
}
