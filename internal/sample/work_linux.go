package sample

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// work uses the processor for the given time and returns how long that took on the
// clock on the wall. It counts processor time, not steps, so that the speed of the
// core does not matter.
func work(amount time.Duration) time.Duration {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	start, before := time.Now(), processorTime()
	for before >= 0 && processorTime()-before < amount {
	}
	if before < 0 {
		return 0
	}
	return time.Since(start)
}

// processorTime is what this thread has used so far, or -1.
func processorTime() time.Duration {
	const thisThread = 3 // CLOCK_THREAD_CPUTIME_ID
	var t syscall.Timespec
	if _, _, errno := syscall.RawSyscall(syscall.SYS_CLOCK_GETTIME, thisThread, uintptr(unsafe.Pointer(&t)), 0); errno != 0 {
		return -1
	}
	return time.Duration(t.Nano())
}
