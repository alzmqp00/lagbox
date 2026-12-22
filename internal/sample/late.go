package sample

import (
	"sync"
	"sync/atomic"
	"time"
)

// lateness measures lag itself instead of guessing it from how busy things are.
// It asks to be woken after a nap and looks at the clock: how much later it gets
// its turn is what a person feels when the mouse stutters.
//
// Some systems let a program that wakes up jump the queue, and make it wait as soon
// as it has real work to do. So when the processor is full, it also does a small
// piece of work now and then, and looks at how long that takes.
type lateness struct {
	mu      sync.Mutex
	sum     time.Duration
	max     time.Duration
	naps    int
	taken   time.Duration // by all pieces of work, with the wait before them
	pieces  int
	fetched float64 // nanoseconds, all measurements of the way to the memory together
	fetches int
	crowded atomic.Bool // the processor was nearly full at the last reading
	working atomic.Bool // it had something to do; the way to the memory of a resting computer says nothing
	stop    chan struct{}
}

const (
	nap       = 100 * time.Millisecond
	asleep    = 5 * time.Second // later than this, the computer itself was sleeping
	piece     = 10 * time.Millisecond
	everyNaps = 5 // a piece of work after every fifth nap: 2 % of one core, only while it is crowded
)

func watchLateness() *lateness {
	l := &lateness{stop: make(chan struct{})}
	go func() {
		memory := newPath()
		for i := 0; ; i++ {
			start := clock()
			select {
			case <-l.stop:
				return
			case <-time.After(nap):
			}
			late := max(clock()-start-nap, 0)
			if late >= asleep {
				continue
			}
			fetch := 0.0
			if l.working.Load() && i%everyNaps == 1 {
				fetch = memory.fetch()
			}
			var took time.Duration
			if l.crowded.Load() && i%everyNaps == 0 {
				took = work(piece)
			}
			l.mu.Lock()
			l.sum += late
			l.max = max(l.max, late)
			l.naps++
			if took > 0 {
				l.taken += late + took
				l.pieces++
			}
			if fetch > 0 {
				l.fetched += fetch
				l.fetches++
			}
			l.mu.Unlock()
		}
	}()
	return l
}

// take returns the mean and the longest delay since the last call, or 0 when there
// was no nap, how many times longer than alone a piece of work took, and how many
// nanoseconds a fetch from memory took. What was not measured is 0.
func (l *lateness) take() (mean, worst time.Duration, slower, fetch float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.naps == 0 {
		return 0, 0, 0, 0
	}
	mean, worst = max(l.sum/time.Duration(l.naps), 1), max(l.max, 1)
	if l.pieces > 0 {
		slower = float64(l.taken) / float64(l.pieces) / float64(piece)
	}
	if l.fetches > 0 {
		fetch = l.fetched / float64(l.fetches)
	}
	l.sum, l.max, l.naps, l.taken, l.pieces, l.fetched, l.fetches = 0, 0, 0, 0, 0, 0, 0
	return mean, worst, slower, fetch
}

// WarmUp is how long it takes until lagbox itself has started and no longer disturbs
// what it measures.
const WarmUp = 500 * time.Millisecond

type watched struct {
	Reader
	late    *lateness
	usual   Usual
	started bool
}

// Open returns the reader of this system.
func Open() (Reader, error) {
	r, err := New()
	if err != nil {
		return nil, err
	}
	return &watched{Reader: r, late: watchLateness()}, nil
}

func (w *watched) Read() (Snapshot, error) {
	s, err := w.Reader.Read()
	s.Late, s.Worst, s.Slower, s.Fetch = w.late.take()
	// Loading the counters of Windows keeps a small computer busy for a moment. What
	// we have caused ourselves is not what somebody wants to know.
	if !w.started {
		s.Late, s.Worst, s.Slower, s.Fetch, w.started = 0, 0, 0, 0, true
	}
	// macOS wakes programs a little late on purpose, to save energy: half of the time more
	// than 1 ms on a computer at rest, and 42 ms with two busy threads for every core. So
	// while there is little to do, a delay proves nothing.
	if System == "macOS" && s.CPU < 0.5 {
		s.Late, s.Worst = 0, 0
	}
	w.late.crowded.Store(s.CPU > 0.8)
	w.late.working.Store(s.CPU >= 0.15)
	w.usual.Learn(s)
	w.usual.Fill(&s)
	return s, err
}

func (w *watched) Close() error {
	close(w.late.stop)
	return w.Reader.Close()
}
