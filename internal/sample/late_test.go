package sample

import (
	"testing"
	"time"
)

func TestLateness(t *testing.T) {
	l := watchLateness()
	defer close(l.stop)
	time.Sleep(5 * nap)
	if mean, worst, _ := l.take(); mean <= 0 || mean > 50*time.Millisecond || worst < mean {
		t.Errorf("a turn came %v late, at worst %v", mean, worst)
	}
	if mean, worst, _ := l.take(); mean != 0 || worst != 0 {
		t.Errorf("%v and %v without a nap in between", mean, worst)
	}
}
