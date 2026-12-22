package sample

import (
	"runtime"
	"time"
)

var clockGettimeNsec = libSystem.find("clock_gettime_nsec_np")

// work uses the processor for the given time and returns how long that took on the
// clock on the wall. It counts processor time, not steps, so that the speed of the
// core does not matter.
func work(amount time.Duration) time.Duration {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	start, before := time.Now(), processorTime()
	if before <= 0 {
		return 0
	}
	for processorTime()-before < amount {
		for i := range uint64(500) {
			workWasDone = workWasDone*31 + i
		}
	}
	return time.Since(start)
}

var workWasDone uint64 // keeps the compiler from removing the work

// processorTime is what this thread has used so far, or 0.
func processorTime() time.Duration {
	const thisThread = 16 // CLOCK_THREAD_CPUTIME_ID
	return time.Duration(clockGettimeNsec.call(thisThread))
}
