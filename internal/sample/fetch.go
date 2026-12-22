//go:build amd64 || (arm64 && linux)

package sample

import (
	"math/rand/v2"
	"sync/atomic"
)

// The processor can work only on what it has fetched from memory. When programs move
// a lot of data, they fight over the way to the memory and push each other's data out
// of the shared cache. Then everything gets slower while the processor looks half
// idle, and no task manager shows it. So lagbox fetches something now and then and
// looks at the clock.

const (
	places = 1024 // how many fetches make one measurement
	apart  = 2048 // bytes from one to the next, too far for the processor to guess where it goes on

	fromCache = 30.0 // nanoseconds. No memory is that fast; the quickest that was measured took 62
)

// path is a chain through two megabytes. Every place says where the next one is, and
// they are in random order, so that each fetch has to wait for the one before.
type path []uint32

func newPath() path {
	p := make(path, places*apart/4)
	order := rand.Perm(places)
	for i, from := range order {
		p[from*apart/4] = uint32(order[(i+1)%places] * apart / 4)
	}
	return p
}

var arrived atomic.Uint32 // keeps the compiler from removing the walk

// fetch returns how many nanoseconds one fetch takes, the best of three walks: the
// others may have been interrupted.
func (p path) fetch() float64 {
	best := 0.0
	for range 3 {
		flush(&p[0], apart, places)
		start, at := clock(), uint32(0)
		for range places {
			at = p[at]
		}
		took := float64(clock()-start) / places
		arrived.Store(at)
		if best == 0 || took < best {
			best = took
		}
	}
	if best < fromCache { // the cache was not emptied, so this says nothing about the memory
		return 0
	}
	return best
}
