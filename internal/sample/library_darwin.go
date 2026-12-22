package sample

import (
	"runtime"
	"syscall"
	"unsafe"
)

// macOS hands out most of its numbers only through libraries. A Go program can call them
// without C, as the standard library does for certificates (crypto/x509/internal/macos).
// Everything is looked up by its name while the program runs: something that is missing in
// some version of macOS then costs one number, and not the whole program.

//go:cgo_import_dynamic libc_dlopen dlopen "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_dlsym dlsym "/usr/lib/libSystem.B.dylib"

var dlopenAddress, dlsymAddress uintptr // in library_darwin.s

//go:linkname sixArguments syscall.syscall6X
func sixArguments(function, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

// function is the address of a function in a library, or 0.
type function uintptr

// call returns 0 when the function does not exist. Everything that the function gets a
// pointer to must be given as an unsafe.Pointer: it is kept in its place until the
// function has returned.
func (f function) call(arguments ...any) uintptr {
	if f == 0 {
		return 0
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	var a [6]uintptr
	for i, x := range arguments {
		switch x := x.(type) {
		case uintptr:
			a[i] = x
		case reference:
			a[i] = uintptr(x)
		case uint32:
			a[i] = uintptr(x)
		case int:
			a[i] = uintptr(x)
		case unsafe.Pointer:
			pin.Pin(x)
			a[i] = uintptr(x)
		default:
			panic("sample: an argument that a library cannot take")
		}
	}
	r, _, _ := sixArguments(uintptr(f), a[0], a[1], a[2], a[3], a[4], a[5])
	return r
}

func cString(s string) unsafe.Pointer { return unsafe.Pointer(unsafe.SliceData(append([]byte(s), 0))) }

// library is one that is open. It stays open as long as the program runs.
type library uintptr

func openLibrary(path string) library {
	const lazy = 1
	return library(function(dlopenAddress).call(cString(path), lazy))
}

func (l library) find(name string) function {
	if l == 0 {
		return 0
	}
	return function(function(dlsymAddress).call(uintptr(l), cString(name)))
}

var (
	libSystem      = openLibrary("/usr/lib/libSystem.B.dylib")
	coreFoundation = openLibrary("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
	ioKit          = openLibrary("/System/Library/Frameworks/IOKit.framework/IOKit")

	machHostSelf        = libSystem.find("mach_host_self")
	hostStatistics      = libSystem.find("host_statistics")
	hostStatistics64    = libSystem.find("host_statistics64")
	notifyRegisterCheck = libSystem.find("notify_register_check")
	notifyGetState      = libSystem.find("notify_get_state")

	cfRelease             = coreFoundation.find("CFRelease")
	cfGetTypeID           = coreFoundation.find("CFGetTypeID")
	cfNumberGetTypeID     = coreFoundation.find("CFNumberGetTypeID")
	cfDictionaryGetTypeID = coreFoundation.find("CFDictionaryGetTypeID")
	cfNumberGetValue      = coreFoundation.find("CFNumberGetValue")
	cfDictionaryGetValue  = coreFoundation.find("CFDictionaryGetValue")
	cfStringCreate        = coreFoundation.find("CFStringCreateWithCString")

	ioServiceMatching    = ioKit.find("IOServiceMatching")
	ioServiceGetMatching = ioKit.find("IOServiceGetMatchingServices")
	ioIteratorNext       = ioKit.find("IOIteratorNext")
	ioObjectRelease      = ioKit.find("IOObjectRelease")
	ioCreateProperty     = ioKit.find("IORegistryEntryCreateCFProperty")
	ioEntryID            = ioKit.find("IORegistryEntryGetRegistryEntryID")
)

// reference is an object of CoreFoundation, or 0. Whoever creates one has to release it.
type reference uintptr

func (r reference) release() {
	if r != 0 {
		cfRelease.call(r)
	}
}

func (r reference) is(kind function) bool {
	return r != 0 && kind != 0 && cfGetTypeID.call(r) == kind.call()
}

// name makes the text by which something is found in a dictionary. It is never released.
func name(text string) reference {
	const utf8 = 0x08000100
	return reference(cfStringCreate.call(0, cString(text), utf8))
}

// number returns a number from a dictionary, or false.
func (r reference) number(key reference) (int64, bool) {
	if key == 0 || !r.is(cfDictionaryGetTypeID) {
		return 0, false
	}
	value := reference(cfDictionaryGetValue.call(r, key)) // still belongs to the dictionary
	if !value.is(cfNumberGetTypeID) {
		return 0, false
	}
	const signed64 = 4
	n := new(int64)
	if byte(cfNumberGetValue.call(value, signed64, unsafe.Pointer(n))) == 0 {
		return 0, false
	}
	return *n, true
}

// devices calls look with every device of a class, with a number that stays the same, and
// with one of its properties. The property is only there until look returns.
func devices(class string, property reference, look func(id uint64, value reference)) {
	matching := ioServiceMatching.call(cString(class)) // the next call releases it
	if matching == 0 || property == 0 {
		return
	}
	iterator := new(uint32)
	if ioServiceGetMatching == 0 || uint32(ioServiceGetMatching.call(0, matching, unsafe.Pointer(iterator))) != 0 {
		return
	}
	defer ioObjectRelease.call(*iterator)
	for {
		device := uint32(ioIteratorNext.call(*iterator))
		if device == 0 {
			return
		}
		id := new(uint64)
		ioEntryID.call(device, unsafe.Pointer(id))
		if value := reference(ioCreateProperty.call(device, property, 0, 0)); value != 0 {
			look(*id, value)
			value.release()
		}
		ioObjectRelease.call(device)
	}
}
