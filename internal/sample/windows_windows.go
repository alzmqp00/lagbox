package sample

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32     = syscall.NewLazyDLL(systemFile("user32.dll"))
	allWindows = user32.NewProc("EnumWindows")
	isHung     = user32.NewProc("IsHungAppWindow")
	isVisible  = user32.NewProc("IsWindowVisible")
	className  = user32.NewProc("GetClassNameW")
	windowOf   = user32.NewProc("GetWindowThreadProcessId")
	attribute  = syscall.NewLazyDLL(systemFile("dwmapi.dll")).NewProc("DwmGetWindowAttribute")

	enumerating sync.Mutex
	stuck       []uintptr
	// Windows calls this once for every window. It can only be created a limited
	// number of times, so there is one for the whole program.
	checkWindow = syscall.NewCallback(func(window, _ uintptr) uintptr {
		// Invisible helper windows often count as hung for days.
		if visible, _, _ := isVisible.Call(window); visible == 0 {
			return 1
		}
		if hung, _, _ := isHung.Call(window); hung == 0 {
			return 1
		}
		// Windows covers a hung window with a copy of its own, called a ghost.
		var class [16]uint16
		className.Call(window, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
		if syscall.UTF16ToString(class[:]) == "Ghost" {
			return 1
		}
		var cloaked uint32 // an app from the store that sleeps in the background
		const dwmCloaked = 14
		attribute.Call(window, dwmCloaked, uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked))
		if cloaked == 0 {
			var id uint32
			windowOf.Call(window, uintptr(unsafe.Pointer(&id)))
			stuck = append(stuck, uintptr(id))
		}
		return 1
	})
)

// hung returns the processes with a window that has not reacted to anything for
// five seconds. It asks Windows, not the window, and never reads a title.
func hung() []uint64 {
	enumerating.Lock()
	defer enumerating.Unlock()
	stuck = stuck[:0]
	allWindows.Call(checkWindow, 0)
	var out []uint64
	for _, id := range stuck {
		out = append(out, uint64(id))
	}
	return out
}
