package term

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	setMode  = kernel32.NewProc("SetConsoleMode")
	getInfo  = kernel32.NewProc("GetConsoleScreenBufferInfo")
)

// takeOver lets every key arrive at once and unseen, and returns how to undo that.
func takeOver() (restore func(), err error) {
	in, out := syscall.Handle(os.Stdin.Fd()), syscall.Handle(os.Stdout.Fd())
	var before, shown uint32
	if err := syscall.GetConsoleMode(in, &before); err != nil {
		return nil, err
	}
	if err := syscall.GetConsoleMode(out, &shown); err != nil {
		return nil, err
	}
	const whole, lines, echo, sequences = 0x1, 0x2, 0x4, 0x200 // of the keyboard
	const understands = 0x4                                    // codes in the output
	if ok, _, err := setMode.Call(uintptr(out), uintptr(shown|understands)); ok == 0 {
		return nil, err // a very old Windows
	}
	if ok, _, err := setMode.Call(uintptr(in), uintptr(before&^(whole|lines|echo)|sequences)); ok == 0 {
		setMode.Call(uintptr(out), uintptr(shown))
		return nil, err
	}
	return func() {
		setMode.Call(uintptr(in), uintptr(before))
		setMode.Call(uintptr(out), uintptr(shown))
	}, nil
}

func size() (columns, lines int) {
	var info struct {
		size, cursor             [2]int16
		attributes               uint16
		left, top, right, bottom int16
		largest                  [2]int16
	}
	if ok, _, _ := getInfo.Call(os.Stdout.Fd(), uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0, 0
	}
	return int(info.right-info.left) + 1, int(info.bottom-info.top) + 1
}

// Blocks tells whether the terminal can show more than plain letters.
func Blocks() bool { return true }
