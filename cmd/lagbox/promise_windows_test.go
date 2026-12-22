package main

import (
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// Go's own file code mentions ws2_32.dll, the network library of Windows, so its
// name is in our program. What counts is that it is never loaded.
func TestNetworkLibraryIsNotLoaded(t *testing.T) {
	loaded := func(name string) bool {
		p, _ := syscall.UTF16PtrFromString(name)
		h, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(uintptr(unsafe.Pointer(p)))
		return h != 0
	}
	if err := run([]string{"-seconds", "1"}, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !loaded("pdh.dll") {
		t.Fatal("this test cannot see loaded libraries")
	}
	if loaded("ws2_32.dll") {
		t.Error("the network library is loaded")
	}
}
