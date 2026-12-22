package main

import (
	"os"
	"syscall"
)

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
