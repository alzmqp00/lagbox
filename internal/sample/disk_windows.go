package sample

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// diskCounters is DISK_PERFORMANCE of winioctl.h.
type diskCounters struct {
	read, written                int64 // bytes
	readTime, writeTime, idle    int64 // in units of 100 ns
	reads, writes, queue, splits uint32
	at                           int64 // in units of 100 ns
	device                       uint32
	manager                      [8]uint16
}

// askDisks lets every disk say what it has done so far. It is opened without any
// right to read or write, which is enough for this question and needs no
// administrator, and closed again, so that a USB disk can still be removed.
func askDisks() map[int]diskCounters {
	out := map[int]diskCounters{}
	for n := range 32 {
		name, err := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, n))
		if err != nil {
			continue
		}
		const noAccess = 0
		h, err := syscall.CreateFile(name, noAccess, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		var c diskCounters
		var size uint32
		const diskPerformance = 0x70020 // IOCTL_DISK_PERFORMANCE
		if syscall.DeviceIoControl(h, diskPerformance, nil, 0, (*byte)(unsafe.Pointer(&c)), uint32(unsafe.Sizeof(c)), &size, nil) == nil {
			out[n] = c
		}
		syscall.CloseHandle(h)
	}
	return out
}

// compareDisks fills in what the busiest disk did between two answers: how busy it was,
// how long one of its requests took, and what it read and wrote. It returns the number of
// that disk, or -1.
func compareDisks(before, after map[int]diskCounters, s *Snapshot) int {
	busiest := -1
	s.DiskBusy, s.DiskDelay, s.DiskRead, s.DiskWrite, s.WriteSize = -1, -1, -1, -1, 0
	for n, now := range after {
		old, ok := before[n]
		passed := float64(now.at - old.at)
		if !ok || passed <= 0 || now.read < old.read || now.written < old.written {
			continue
		}
		busy := min(max(1-float64(now.idle-old.idle)/passed, 0), 1)
		if busy < s.DiskBusy || busy == s.DiskBusy && n > busiest { // of two that are equally busy, always the same one
			continue
		}
		s.DiskBusy, s.DiskDelay, s.WriteSize, busiest = busy, 0, 0, n
		s.DiskRead, s.DiskWrite = float64(now.read-old.read)/passed*1e7, float64(now.written-old.written)/passed*1e7
		reads, writes := now.reads-old.reads, now.writes-old.writes
		if requests := reads + writes; requests > 0 {
			waited := (now.readTime - old.readTime) + (now.writeTime - old.writeTime)
			s.DiskDelay = time.Duration(waited*100) / time.Duration(requests)
		} else { // whoever waits has waited at least that long, and nothing has come back yet
			s.DiskDelay = time.Duration(busy * passed * 100)
		}
		if writes > 0 {
			s.WriteSize = float64(now.written-old.written) / float64(writes)
		}
	}
	return busiest
}

// readDelay is how long one read took, the mean of the disks in only, or of all disks if
// that is empty. It is 0 when nothing was read.
func readDelay(before, after map[int]diskCounters, only map[int]bool) time.Duration {
	var took int64
	var reads uint32
	for n, now := range after {
		if old, ok := before[n]; ok && (len(only) == 0 || only[n]) {
			took += now.readTime - old.readTime
			reads += now.reads - old.reads
		}
	}
	if reads == 0 || took < 0 {
		return 0
	}
	return time.Duration(took*100) / time.Duration(reads)
}

// drives tells which letters belong to which disk.
type drives struct {
	names map[int]string // "D:" or "D: E:"
	pages map[int]bool   // the disks that memory is moved to, and that programs are loaded from
}

func findDrives() drives {
	d := drives{map[int]string{}, map[int]bool{}}
	paging := os.Getenv("SystemDrive") + " " + strings.Join(pageFileNames(), " ")
	mask, _, _ := kernel32.NewProc("GetLogicalDrives").Call()
	kind := kernel32.NewProc("GetDriveTypeW")
	for letter := 'C'; letter <= 'Z'; letter++ {
		if mask>>(letter-'A')&1 == 0 {
			continue
		}
		name := string(letter) + ":"
		root, _ := syscall.UTF16PtrFromString(name + `\`)
		const removable, fixed = 2, 3 // not a network drive, which may keep us waiting
		if k, _, _ := kind.Call(uintptr(unsafe.Pointer(root))); k != removable && k != fixed {
			continue
		}
		n, ok := diskOf(name)
		if !ok {
			continue
		}
		d.names[n] = strings.TrimSpace(d.names[n] + " " + name)
		if strings.Contains(strings.ToUpper(paging), name) {
			d.pages[n] = true
		}
	}
	return d
}

// diskOf returns the number of the disk that a drive letter is on.
func diskOf(drive string) (int, bool) {
	path, err := syscall.UTF16PtrFromString(`\\.\` + drive)
	if err != nil {
		return 0, false
	}
	const noAccess = 0
	h, err := syscall.CreateFile(path, noAccess, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, false
	}
	defer syscall.CloseHandle(h)
	var number struct{ kind, disk, partition uint32 } // STORAGE_DEVICE_NUMBER
	var size uint32
	const askNumber, isDisk = 0x2D1080, 7 // IOCTL_STORAGE_GET_DEVICE_NUMBER, FILE_DEVICE_DISK
	err = syscall.DeviceIoControl(h, askNumber, nil, 0, (*byte)(unsafe.Pointer(&number)), uint32(unsafe.Sizeof(number)), &size, nil)
	return int(number.disk), err == nil && number.kind == isDisk
}

// pageCounters is the part of SYSTEM_PERFORMANCE_INFORMATION that tells how often
// memory had to be fetched from disk or moved there. The numbers start again from
// zero after four billion, which subtraction does not mind.
type pageCounters struct {
	_         [80]byte
	pagesRead uint32 // pages that had to come from disk
	reads     uint32 // in this many requests
	_         [8]byte
	pagesOut  uint32 // pages moved to the page file
}

func askPages() (pageCounters, bool) {
	var b [1024]byte
	var size uint32
	const performanceInformation = 2
	status, _, _ := systemInfo.Call(performanceInformation, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&size)))
	return *(*pageCounters)(unsafe.Pointer(&b[0])), status == 0 && size >= uint32(unsafe.Sizeof(pageCounters{}))
}
