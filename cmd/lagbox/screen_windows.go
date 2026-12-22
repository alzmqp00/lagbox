package main

import (
	"os"
	"syscall"
	"unsafe"
)

// startedByDoubleClick tells whether nobody can read what we print: either there is no
// terminal at all, or an older Windows has opened one only for this program, which would
// close together with it.
func startedByDoubleClick() bool {
	var programs [4]uint32
	n, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&programs[0])), uintptr(len(programs)))
	return n <= 1
}

// startedAtLogin tells whether Windows has started lagbox through a shortcut in the startup
// folder. Then nobody has asked for a window, and it goes next to the clock at once.
func startedAtLogin() bool {
	var info syscall.StartupInfo
	const titleIsShortcut = 0x800
	if syscall.GetStartupInfo(&info) != nil || info.Flags&titleIsShortcut == 0 || info.Title == nil {
		return false
	}
	return inStartupFolder(syscall.UTF16ToString((*[1 << 15]uint16)(unsafe.Pointer(info.Title))[:]))
}

// openScreen prepares the window for decoration, if there is one, and returns how to
// leave it as it was.
func openScreen() (restore func()) {
	restore = func() {}
	var mode uint32
	handle := syscall.Handle(os.Stdout.Fd())
	if !wanted() || syscall.GetConsoleMode(handle, &mode) != nil {
		return restore
	}
	const understandsStyles = 4 // ENABLE_VIRTUAL_TERMINAL_PROCESSING
	set := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	if ok, _, _ := set.Call(uintptr(handle), uintptr(mode|understandsStyles)); ok == 0 {
		return restore // an old window, which would show the codes
	}
	styled = true
	return func() { set.Call(uintptr(handle), uintptr(mode)) }
}
