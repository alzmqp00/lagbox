//go:build linux || darwin

package term

import (
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func ioctl(what uintptr, with unsafe.Pointer) error {
	if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), what, uintptr(with)); err != 0 {
		return err
	}
	return nil
}

// takeOver lets every key arrive at once and unseen, and returns how to undo that.
func takeOver() (restore func(), err error) {
	var before syscall.Termios
	if err := ioctl(getAttributes, unsafe.Pointer(&before)); err != nil {
		return nil, err
	}
	if columns, _ := size(); columns == 0 { // the output goes somewhere else
		return nil, syscall.ENOTTY
	}
	raw := before
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	if err := ioctl(setAttributes, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	return func() { ioctl(setAttributes, unsafe.Pointer(&before)) }, nil
}

func size() (columns, lines int) {
	var s struct{ lines, columns, width, height uint16 }
	if _, _, err := syscall.Syscall(syscall.SYS_IOCTL, os.Stdout.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&s))); err != 0 {
		return 0, 0
	}
	return int(s.columns), int(s.lines)
}

// Blocks tells whether the terminal can show more than plain letters.
func Blocks() bool {
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if value := strings.ToLower(os.Getenv(name)); value != "" {
			return strings.Contains(value, "utf-8") || strings.Contains(value, "utf8")
		}
	}
	return false
}
