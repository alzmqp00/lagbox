package speak

import (
	"syscall"
	"unsafe"
)

// system asks Windows for the language of its menus, such as "zh-TW".
func system() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	id, _, _ := kernel32.NewProc("GetUserDefaultUILanguage").Call()
	var name [85]uint16
	kernel32.NewProc("LCIDToLocaleName").Call(id&0xFFFF, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)), 0)
	return syscall.UTF16ToString(name[:])
}
