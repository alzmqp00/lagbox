package main

import (
	"runtime"
	"sync"
	"time"
)

func init() { more["heat"] = heat }

// multiply keeps the widest calculating units of the processor busy, which needs far
// more power than counting. It does nothing on a processor without AVX2 and FMA.
//
//go:noescape
func multiply(rounds int) (done bool)

// heat makes the processor use as much power as it can, on all cores.
func heat(end time.Time) {
	var wait sync.WaitGroup
	for range runtime.NumCPU() {
		wait.Go(func() {
			for time.Now().Before(end) && multiply(1<<20) {
			}
		})
	}
	wait.Wait()
}
