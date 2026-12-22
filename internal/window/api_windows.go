package window

import (
	"runtime"
	"syscall"
	"unsafe"
)

// Windows itself, without anybody else's package in between.
var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL(systemFile("user32.dll"))
	gdi32    = syscall.NewLazyDLL(systemFile("gdi32.dll"))
	comctl32 = syscall.NewLazyDLL("comctl32.dll") // the manifest decides which version, so no path here
	uxtheme  = syscall.NewLazyDLL(systemFile("uxtheme.dll"))
	shell32  = syscall.NewLazyDLL(systemFile("shell32.dll"))
	dwmapi   = syscall.NewLazyDLL(systemFile("dwmapi.dll"))
	advapi32 = syscall.NewLazyDLL(systemFile("advapi32.dll"))
	ntdll    = syscall.NewLazyDLL("ntdll.dll")
)

func systemFile(name string) string {
	buffer := make([]uint16, 260)
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 || int(n) >= len(buffer) {
		return `C:\Windows\System32\` + name
	}
	return syscall.UTF16ToString(buffer[:n]) + `\` + name
}

var procs = map[string]*syscall.LazyProc{}

// call calls a function of Windows with numbers and pointers. Only the thread of the
// window may use it.
func call(dll *syscall.LazyDLL, name string, args ...any) uintptr {
	p := procs[name]
	if p == nil {
		p = dll.NewProc(name)
		procs[name] = p
	}
	return invoke(p, args...)
}

func user(name string, args ...any) uintptr { return call(user32, name, args...) }
func gdi(name string, args ...any) uintptr  { return call(gdi32, name, args...) }

// settled is never read. A pointer that is stored in it belongs to something on the heap.
var settled unsafe.Pointer

// invoke makes sure that what Windows gets a pointer to stays where it is and is not
// thrown away before Windows has returned. Windows calls our own code in between, whose
// stack may have to grow; everything on it moves then. A pointer that has been turned
// into a number does not protect anything, so it has to arrive here as a pointer.
func invoke(p *syscall.LazyProc, args ...any) uintptr {
	if p.Find() != nil {
		return 0 // an older Windows
	}
	return invokeAt(p.Addr(), args...)
}

func invokeAt(address uintptr, args ...any) uintptr {
	var raw [15]uintptr
	for i, a := range args {
		switch v := a.(type) {
		case uintptr:
			raw[i] = v
		case int:
			raw[i] = uintptr(v)
		case int32:
			raw[i] = uintptr(v)
		case uint32:
			raw[i] = uintptr(v)
		case unsafe.Pointer:
			settled = v
			raw[i] = uintptr(v)
		default:
			panic("neither a number nor a pointer")
		}
	}
	r, _, _ := syscall.SyscallN(address, raw[:len(args)]...)
	runtime.KeepAlive(args)
	return r
}

func ptr[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) }

func wide(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil { // a zero in the middle
		p, _ = syscall.UTF16PtrFromString("?")
	}
	return p
}

type rect struct{ left, top, right, bottom int32 }

func (r rect) w() int { return int(r.right - r.left) }
func (r rect) h() int { return int(r.bottom - r.top) }

type position struct{ x, y int32 }

type message struct {
	window  uintptr
	number  uint32
	w, l    uintptr
	time    uint32
	at      position
	private uint32
}

type windowClass struct {
	size, style                        uint32
	procedure                          uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type painting struct {
	dc              uintptr
	erase           int32
	area            rect
	restore, update int32
	reserved        [32]byte
}

type header struct { // NMHDR
	from, id uintptr
	code     int32
}

type listItem struct { // LVITEMW
	mask               uint32
	item, sub          int32
	state, stateMask   uint32
	text               *uint16
	textMax, image     int32
	param              uintptr
	indent, group      int32
	columns            uint32
	columnList, format uintptr
	groupIndex         int32
}

type listColumn struct { // LVCOLUMNW
	mask                                   uint32
	format, width                          int32
	text                                   *uint16
	textMax, sub, image, order             int32
	minimalWidth, defaultWidth, idealWidth int32
}

type listChange struct { // NMLISTVIEW
	header
	item, sub                   int32
	newState, oldState, changed uint32
	at                          position
	param                       uintptr
}

type customDraw struct { // NMCUSTOMDRAW, as far as we need it
	header
	stage uint32
	dc    uintptr
}

type emptyList struct { // NMLVEMPTYMARKUP
	header
	flags  uint32
	markup [2084]uint16
}

type tabItem struct { // TCITEMW
	mask, state, stateMask uint32
	text                   *uint16
	textMax, image         int32
	param                  uintptr
}

type notifyIcon struct { // NOTIFYICONDATAW
	size             uint32
	window           uintptr
	id, flags, reply uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloon          uintptr
}

type font struct { // LOGFONTW
	height, width, escapement, orientation, weight                                        int32
	italic, underline, strike, charset, outPrecision, clipPrecision, quality, pitchFamily byte
	face                                                                                  [32]uint16
}

type metrics struct { // NONCLIENTMETRICSW
	size                                                     uint32
	border, scrollWidth, scrollHeight, titleWidth, titleHigh int32
	title                                                    font
	smallWidth, smallHeight                                  int32
	small                                                    font
	menuWidth, menuHeight                                    int32
	menu, status, message                                    font
	padded                                                   int32
}

const (
	msgCreate       = 0x0001
	msgDestroy      = 0x0002
	msgSize         = 0x0005
	msgActivate     = 0x0006
	msgTimer        = 0x0113
	msgFocus        = 0x0007
	msgPaint        = 0x000F
	msgPrintClient  = 0x0318
	msgClose        = 0x0010
	msgErase        = 0x0014
	msgColours      = 0x0015
	msgSettings     = 0x001A
	msgFrame        = 0x0085
	msgFrameActive  = 0x0086
	msgMenuBar      = 0x0091
	msgMenuItem     = 0x0092
	msgColourEdit   = 0x0133
	msgColourList   = 0x0134
	msgColourButton = 0x0135
	msgColourText   = 0x0138
	msgMinMax       = 0x0024
	msgSetFont      = 0x0030
	msgNotify       = 0x004E
	msgKeyDown      = 0x0100
	msgCommand      = 0x0111
	msgSysCommand   = 0x0112
	msgMouseMove    = 0x0200
	msgLeftDown     = 0x0201
	msgLeave        = 0x02A3
	msgNewDPI       = 0x02E0
	msgNews         = 0x8001 // something was measured
	msgTray         = 0x8002
	msgShow         = 0x8003 // a second lagbox was started

	childVisible = 0x50000000
	tabStop      = 0x00010000
)
