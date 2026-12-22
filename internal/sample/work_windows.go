package sample

import (
	"runtime"
	"sync"
	"time"
	"unsafe"
)

var (
	threadCycles = kernel32.NewProc("QueryThreadCycleTime")

	calibrated    sync.Once
	cyclesPerNano float64
	workWasDone   uint64 // keeps the compiler from removing the work
)

// work uses the processor for the given time and returns how long that took on the
// clock on the wall. The usual times of a thread on Windows move in steps of 16 ms,
// so this counts cycles. They tick at a fixed rate, whatever the speed of the core.
func work(amount time.Duration) time.Duration {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	calibrated.Do(func() {
		// The same work in short pieces. The best one is the one that nobody interrupted.
		for range 12 {
			const some = 1_000_000 // well under a millisecond
			if took := burn(some); took > 0 {
				cyclesPerNano = max(cyclesPerNano, some/float64(took))
			}
		}
	})
	if cyclesPerNano == 0 {
		return 0
	}
	return burn(cyclesPerNano * float64(amount))
}

// burn uses up a number of cycles and returns the time that passed.
func burn(amount float64) time.Duration {
	start, before := clock(), cycles()
	if before == 0 {
		return 0
	}
	for float64(cycles()-before) < amount {
		for i := range uint64(500) {
			workWasDone = workWasDone*31 + i
		}
	}
	return clock() - start
}

// cycles is what this thread has used so far, or 0.
func cycles() uint64 {
	const thisThread = ^uintptr(1)
	var n uint64
	if ok, _, _ := threadCycles.Call(thisThread, uintptr(unsafe.Pointer(&n))); ok == 0 {
		return 0
	}
	return n
}
