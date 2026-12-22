package recorder

import (
	"io"
	"os"
	"syscall"
)

// lock opens a file that nobody else can open until it is closed. Windows closes
// it when the program ends, even after a crash.
func lock(path string) (io.Closer, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const sharedWithNobody, alreadyInUse = 0, syscall.Errno(32)
	h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE, sharedWithNobody, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err == alreadyInUse {
		return nil, ErrRecording
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

// unlock deletes the file as well. Windows does not delete one that somebody holds.
func unlock(held io.Closer, path string) {
	held.Close()
	os.Remove(path)
}
