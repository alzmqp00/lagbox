package sample

import (
	"sync"
	"time"
)

// lateness measures lag itself instead of guessing it from how busy things are.
// It asks to be woken after a nap and looks at the clock: how much later it gets
// its turn is what a person feels when the mouse stutters.
type lateness struct {
	mu   sync.Mutex
	sum  time.Duration
	max  time.Duration
	naps int
	stop chan struct{}
}

const (
	nap    = 100 * time.Millisecond
	asleep = 5 * time.Second // later than this, the computer itself was sleeping
)

func watchLateness() *lateness {
	l := &lateness{stop: make(chan struct{})}
	go func() {
		for {
			start := time.Now()
			select {
			case <-l.stop:
				return
			case <-time.After(nap):
			}
			if late := time.Since(start) - nap; late < asleep {
				l.mu.Lock()
				l.sum += max(late, 0)
				l.max = max(l.max, late)
				l.naps++
				l.mu.Unlock()
			}
		}
	}()
	return l
}

// take returns the mean and the longest delay since the last call, or 0 when
// there was no nap.
func (l *lateness) take() (mean, worst time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.naps == 0 {
		return 0, 0
	}
	mean, worst = max(l.sum/time.Duration(l.naps), 1), max(l.max, 1)
	l.sum, l.max, l.naps = 0, 0, 0
	return mean, worst
}

type watched struct {
	Reader
	late *lateness
}

// Open returns the reader of this system. On macOS the delay stays unknown: timers
// there may be late on purpose, to save energy, and nobody has measured how much.
func Open() (Reader, error) {
	r, err := New()
	if err != nil || System == "macOS" {
		return r, err
	}
	return &watched{r, watchLateness()}, nil
}

func (w *watched) Read() (Snapshot, error) {
	s, err := w.Reader.Read()
	s.Late, s.Worst = w.late.take()
	return s, err
}

func (w *watched) Close() error {
	close(w.late.stop)
	return w.Reader.Close()
}
