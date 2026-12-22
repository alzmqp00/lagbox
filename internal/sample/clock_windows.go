package sample

import (
	"time"
	"unsafe"
)

var (
	counter   = kernel32.NewProc("QueryPerformanceCounter")
	frequency = func() int64 {
		var f int64
		kernel32.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&f)))
		return max(f, 1)
	}()
)

// clock measures short times. The one in the package time moves in steps on
// Windows: half a millisecond while a browser is open, but up to 16 ms on a quiet
// computer, which would look like lag.
func clock() time.Duration {
	var n int64
	counter.Call(uintptr(unsafe.Pointer(&n)))
	return time.Duration(n/frequency*1e9 + n%frequency*1e9/frequency)
}
