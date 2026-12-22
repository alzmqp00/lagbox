//go:build linux || darwin

package recorder

import (
	"io"
	"os"
	"syscall"
)

// lock holds a file until it is closed. The system lets go of it when the
// program ends, even after a crash.
func lock(path string) (io.Closer, error) {
	for range 5 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			f.Close()
			if err == syscall.EWOULDBLOCK {
				return nil, ErrRecording
			}
			return nil, err
		}
		// Somebody may have deleted it in the meantime. Then the next one would lock
		// another file with the same name, and both would write.
		mine, err := f.Stat()
		there, gone := os.Stat(path)
		if err == nil && gone == nil && os.SameFile(mine, there) {
			return f, nil
		}
		f.Close()
	}
	return nil, ErrRecording
}

// unlock deletes the file as well, while nobody else can have it.
func unlock(held io.Closer, path string) {
	os.Remove(path)
	held.Close()
}
