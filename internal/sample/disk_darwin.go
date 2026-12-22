package sample

import (
	"sync"
	"time"
)

// macOS tells how long all requests to a disk took together, but not how long the disk
// was busy: a hundred requests that wait for the same tenth of a second count as ten
// seconds. So lagbox looks ten times a second whether the disk has finished anything. The
// share of those moments and the sum of the times are both too high, in different ways,
// and the smaller one is close to the truth.
type diskWatch struct {
	mu      sync.Mutex
	host    *host
	looks   int
	active  map[uint64]int // looks at which the disk had done something
	seen    map[uint64]macDisk
	taken   map[uint64]macDisk // what it had done at the last call of take
	stopped chan struct{}
}

func watchDisks(h *host) *diskWatch {
	now := h.disks()
	w := &diskWatch{host: h, active: map[uint64]int{}, seen: now, taken: now, stopped: make(chan struct{})}
	if len(now) == 0 {
		return w
	}
	go func() {
		tick := time.NewTicker(nap)
		defer tick.Stop()
		for {
			select {
			case <-w.stopped:
				return
			case <-tick.C:
				w.look()
			}
		}
	}()
	return w
}

func (w *diskWatch) look() {
	now := w.host.disks()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.looks++
	for id, d := range now {
		if old, ok := w.seen[id]; ok && d.requests != old.requests {
			w.active[id]++
		}
	}
	w.seen = now
}

// take fills in what the disks have done since the last call.
func (w *diskWatch) take(s *Snapshot, elapsed float64) {
	w.look()
	w.mu.Lock()
	defer w.mu.Unlock()
	fillMacDisks(s, w.taken, w.seen, w.active, w.looks, elapsed)
	w.taken, w.active, w.looks = w.seen, map[uint64]int{}, 0
}

func (w *diskWatch) close() { close(w.stopped) }
