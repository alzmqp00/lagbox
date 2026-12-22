package sample

import (
	"testing"
	"unsafe"
)

func TestWindowsKeepsUsInMemory(t *testing.T) {
	self, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	ask := func() (least, most uintptr, flags uint32) {
		kernel32.NewProc("GetProcessWorkingSetSizeEx").Call(self, uintptr(unsafe.Pointer(&least)), uintptr(unsafe.Pointer(&most)), uintptr(unsafe.Pointer(&flags)))
		return
	}
	before, max, was := ask()
	defer kernel32.NewProc("SetProcessWorkingSetSizeEx").Call(self, before, max, uintptr(was))
	if !StayInMemory() {
		t.Fatal("Windows refused")
	}
	if least, _, flags := ask(); least != reserved || flags&1 == 0 {
		t.Errorf("%d bytes, flags %x", least, flags)
	}
	// Now Windows is asked to throw out everything it can.
	const all = ^uintptr(0)
	kernel32.NewProc("K32EmptyWorkingSet").Call(self, all)
	if least, _, _ := ask(); least != reserved {
		t.Errorf("only %d bytes afterwards", least)
	}
}
