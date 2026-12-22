package sample

import (
	"testing"
	"time"
)

func TestLateness(t *testing.T) {
	l := watchLateness()
	defer close(l.stop)
	time.Sleep(5 * nap)
	if mean, worst, _, fetch := l.take(); mean <= 0 || fetch < 0 || fetch > 5000 || mean > 50*time.Millisecond || worst < mean {
		t.Errorf("a turn came %v late, at worst %v, and a fetch took %.0f ns", mean, worst, fetch)
	}
	if mean, worst, _, _ := l.take(); mean != 0 || worst != 0 {
		t.Errorf("%v and %v without a nap in between", mean, worst)
	}
}
