package main

import (
	"net"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")

func init() {
	more["hang"], more["freeze"], more["promise"], more["ports"] = hang, freeze, promise, ports
	take = commit
	// Windows moves programs in the background to the slow cores. A slowdown that
	// stays there is none.
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	self, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	setting := struct{ version, control, state uint32 }{1, 1, 0}
	kernel32.NewProc("SetProcessInformation").Call(self, 4, uintptr(unsafe.Pointer(&setting)), unsafe.Sizeof(setting))
}

// hang shows a small window that answers for a second and then stops, like a
// program that is stuck. It closes by itself.
func hang(end time.Time) {
	runtime.LockOSThread()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	title, _ := syscall.UTF16PtrFromString("lagbox test: this window hangs and closes by itself")
	const overlappedVisible = 0x10CF0000
	h, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)), overlappedVisible, 80, 80, 460, 90, 0, 0, 0, 0)
	var message [64]byte
	for start := time.Now(); time.Since(start) < time.Second; time.Sleep(10 * time.Millisecond) {
		for {
			if more, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&message[0])), 0, 0, 0, 1); more == 0 {
				break
			}
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message[0])))
		}
	}
	time.Sleep(time.Until(end))
	user32.NewProc("DestroyWindow").Call(h)
}

// commit asks Windows for memory and returns nil when there is none left.
func commit(size int) []byte {
	const reserveAndCommit, readWrite = 0x3000, 4
	p, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("VirtualAlloc").Call(0, uintptr(size), reserveAndCommit, readWrite)
	if p == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), size)
}

// promise lets Windows promise nearly all of its virtual memory, without using any of it.
// Other programs can fail then, so this is only for a computer that nobody needs.
func promise(end time.Time) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	for time.Now().Before(end) {
		m := struct {
			size, load                                        uint32
			total, free, limit, left, virtual, unused, filler uint64
		}{size: 64}
		kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
		if m.left*1000 < m.limit*12 { // Windows may make the page file larger, so look again
			time.Sleep(200 * time.Millisecond)
			continue
		}
		commit(32 << 20)
	}
}

// ports takes 14,000 of the 16,384 ports of UDP. The rest of the computer still finds some.
func ports(end time.Time) {
	for range 14000 {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			break
		}
		defer c.Close()
	}
	time.Sleep(time.Until(end))
}

// freeze lets programs of higher priority take every core for 0.7 seconds, again
// and again. Everything else on the computer stands still that long.
func freeze(end time.Time) {
	const high = 0x80
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	self, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	for time.Now().Before(end) {
		kernel32.NewProc("SetPriorityClass").Call(self, high)
		spin(runtime.NumCPU(), time.Now().Add(700*time.Millisecond))
		time.Sleep(4 * time.Second)
	}
}
