package sample

import (
	"fmt"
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

// compareDisks fills in what the disks did between two answers: how busy the busiest
// one was, how long one of its requests took, and what all of them read and wrote.
// It returns the number of the busiest one, or -1.
func compareDisks(before, after map[int]diskCounters, s *Snapshot) int {
	busiest := -1
	var bytes, writes float64
	s.DiskBusy, s.DiskDelay, s.DiskRead, s.DiskWrite = -1, -1, -1, -1
	for n, now := range after {
		old, ok := before[n]
		passed := float64(now.at - old.at)
		if !ok || passed <= 0 || now.read < old.read || now.written < old.written {
			continue
		}
		s.DiskRead = max(s.DiskRead, 0) + float64(now.read-old.read)/passed*1e7
		s.DiskWrite = max(s.DiskWrite, 0) + float64(now.written-old.written)/passed*1e7
		bytes, writes = bytes+float64(now.written-old.written), writes+float64(now.writes-old.writes)
		busy := min(max(1-float64(now.idle-old.idle)/passed, 0), 1)
		if busy <= s.DiskBusy {
			continue
		}
		s.DiskBusy, s.DiskDelay, busiest = busy, 0, n
		if requests := (now.reads - old.reads) + (now.writes - old.writes); requests > 0 {
			waited := (now.readTime - old.readTime) + (now.writeTime - old.writeTime)
			s.DiskDelay = time.Duration(waited*100) / time.Duration(requests)
		}
	}
	if writes > 0 {
		s.WriteSize = bytes / writes
	}
	return busiest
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
