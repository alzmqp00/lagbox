package sample

import (
	"fmt"
	"runtime"
	"slices"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// System is what the operating system is called in a sentence.
const System = "Windows"

// The standard library is enough. golang.org/x/sys/windows would be more
// comfortable, but it links the network package into the program.
var (
	kernel32    = syscall.NewLazyDLL("kernel32.dll") // these two are part of every process already
	ntdll       = syscall.NewLazyDLL("ntdll.dll")
	memoryState = kernel32.NewProc("GlobalMemoryStatusEx")
	systemTimes = kernel32.NewProc("GetSystemTimes")
	systemInfo  = ntdll.NewProc("NtQuerySystemInformation")

	pdh        = syscall.NewLazyDLL(systemFile("pdh.dll"))
	pdhOpen    = pdh.NewProc("PdhOpenQueryW")
	pdhAdd     = pdh.NewProc("PdhAddEnglishCounterW") // English names work on every language of Windows
	pdhCollect = pdh.NewProc("PdhCollectQueryData")
	pdhValues  = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhClose   = pdh.NewProc("PdhCloseQuery")
)

// systemFile gives the full path of a system library, so that a file with the
// same name next to the program cannot take its place.
func systemFile(name string) string {
	buffer := make([]uint16, 260)
	n, _, _ := kernel32.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 || int(n) >= len(buffer) {
		return `C:\Windows\System32\` + name
	}
	return syscall.UTF16ToString(buffer[:n]) + `\` + name
}

// processInfo is SYSTEM_PROCESS_INFORMATION for 64-bit Windows.
type processInfo struct {
	next, threads                            uint32
	workingSetPrivate                        int64
	hardFaults, maxThreads                   uint32
	cycles                                   uint64
	created, user, kernel                    int64
	nameLength, nameSize                     uint16 // in bytes
	name                                     *uint16
	priority                                 int32
	id, parent                               uintptr
	handles, session                         uint32
	key, peakVirtual, virtual                uintptr
	pageFaults                               uint32
	peakWorkingSet, workingSet               uintptr
	peakPaged, paged, peakNonPaged, nonPaged uintptr
	pageFile, peakPageFile, private          uintptr
	reads, writes, others                    int64
	bytesRead, bytesWritten, bytesOther      int64
}

// threadInfo is SYSTEM_THREAD_INFORMATION. One for each thread follows a processInfo.
type threadInfo struct {
	kernel, user, created         int64
	waited                        uint32
	start, process, id            uintptr
	priority, base                int32
	switches, state, reason, fill uint32
}

type threadTime struct{ created, cpu int64 }

type times struct {
	created int64
	cpu     int64 // in units of 100 ns
	io      int64 // bytes
}

type windowsReader struct {
	query    uintptr
	counters map[string]uintptr
	last     map[uintptr]times
	threads  map[uintptr]threadTime
	idle     int64 // of all cores together
	total    int64
	at       time.Duration
	buffer   []byte
}

func New() (Reader, error) {
	runAtFullSpeed()
	r := &windowsReader{counters: map[string]uintptr{}, buffer: make([]byte, 1<<20)}
	if code, _, _ := pdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&r.query))); code != 0 {
		return nil, fmt.Errorf("performance counters are not available (0x%x)", code)
	}
	for name, path := range map[string]string{
		"pages": `\Memory\Pages Input/sec`,
		"out":   `\Memory\Pages Output/sec`,
		"reads": `\Memory\Page Reads/sec`,
		"idle":  `\PhysicalDisk(*)\% Idle Time`,
		"delay": `\PhysicalDisk(*)\Avg. Disk sec/Transfer`,
		"speed": `\Processor Information(_Total)\% Processor Performance`,
		"gpu":   `\GPU Engine(*)\Utilization Percentage`,
	} {
		p, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return nil, err
		}
		var c uintptr
		if code, _, _ := pdhAdd.Call(r.query, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&c))); code == 0 {
			r.counters[name] = c // a missing counter stays unknown instead of failing
		}
	}
	pdhCollect.Call(r.query)
	if _, err := r.processes(); err != nil {
		return nil, err
	}
	r.busy()
	return r, nil
}

// runAtFullSpeed asks Windows not to move this program to the slow cores, which it
// does with programs in the background. Our own waiting would then say more about
// those cores than about what the person in front of the screen feels.
func runAtFullSpeed() {
	self, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	const powerThrottling = 4
	setting := struct{ version, control, state uint32 }{1, 1, 0}
	kernel32.NewProc("SetProcessInformation").Call(self, powerThrottling, uintptr(unsafe.Pointer(&setting)), unsafe.Sizeof(setting))
}

func (r *windowsReader) Close() error {
	pdhClose.Call(r.query)
	return nil
}

func (r *windowsReader) Read() (Snapshot, error) {
	pdhCollect.Call(r.query)
	all, err := r.processes()
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Time: time.Now(), Cores: runtime.NumCPU(), CPU: r.busy(), GPU: -1}
	if use := r.values("gpu"); len(use) > 0 {
		s.GPU = graphics(use, all)
	}
	s.Programs = merge(all, 6)
	for _, id := range hung() {
		for _, p := range all {
			if p.id == id && !slices.Contains(s.Hung, p.name) {
				s.Hung = append(s.Hung, p.name)
			}
		}
	}
	s.PageIns, s.PageOuts = first(r.values("pages"), 1), first(r.values("out"), 1)
	s.Speed = first(r.values("speed"), 100)
	s.DiskBusy, s.DiskDelay = -1, -1
	delays := r.values("delay")
	for disk, idle := range r.values("idle") {
		if busy := min(max(1-idle/100, 0), 1); disk != "_Total" && busy > s.DiskBusy {
			s.DiskBusy, s.DiskDelay = busy, -1
			if delay, ok := delays[disk]; ok {
				s.DiskDelay = time.Duration(delay * float64(time.Second))
			}
		}
	}

	// A program that needs a page from disk stands still until it is there. Loading a
	// program takes few large reads, a lack of memory causes many small ones.
	if reads := first(r.values("reads"), 1); reads >= 0 && s.DiskDelay >= 0 {
		s.Pressure = &Pressure{CPU: -1, Memory: min(reads*s.DiskDelay.Seconds(), 1), Disk: -1}
	}

	m := struct {
		size, load                                                       uint32
		total, free, pageTotal, pageFree, virtualTotal, virtualFree, ext uint64
	}{size: 64}
	if ok, _, callErr := memoryState.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return s, callErr
	}
	s.MemTotal, s.MemFree, s.Commit = m.total, m.free, -1
	if m.pageTotal > 0 {
		s.Commit = 1 - float64(m.pageFree)/float64(m.pageTotal)
	}
	return s, nil
}

// busy is the share of processor time that was used since the last call. It uses
// no clock: a computer that sleeps for a night is not busy, although time passes.
func (r *windowsReader) busy() float64 {
	var idle, kernel, user int64 // the time of the kernel includes the idle time
	if ok, _, _ := systemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok == 0 {
		return -1
	}
	passed, unused := kernel+user-r.total, idle-r.idle
	r.total, r.idle = kernel+user, idle
	if passed <= 0 {
		return -1
	}
	return min(max(1-float64(unused)/float64(passed), 0), 1)
}

// processes reads the whole process table with one call, which needs no
// permission on any of the processes. It returns rates since the last call.
func (r *windowsReader) processes() ([]process, error) {
	for {
		const processInformation, lengthMismatch = 5, 0xC0000004
		var need uint32
		status, _, _ := systemInfo.Call(processInformation, uintptr(unsafe.Pointer(&r.buffer[0])), uintptr(len(r.buffer)), uintptr(unsafe.Pointer(&need)))
		if status == 0 {
			break
		}
		if uint32(status) != lengthMismatch {
			return nil, fmt.Errorf("cannot read the process table (0x%x)", uint32(status))
		}
		r.buffer = make([]byte, max(int(need)+1<<16, 2*len(r.buffer)))
	}
	now := clock()
	elapsed := (now - r.at).Seconds()
	seen := make(map[uintptr]times, len(r.last))
	threads := make(map[uintptr]threadTime, len(r.threads))
	var out []process
	for offset := uintptr(0); ; {
		p := (*processInfo)(unsafe.Pointer(&r.buffer[offset]))
		t := times{created: p.created, cpu: p.user + p.kernel, io: p.bytesRead + p.bytesWritten}
		if p.id != 0 { // number 0 stands for the time that nobody uses
			seen[p.id] = t
			q := process{id: uint64(p.id), name: display(text(p.name, int(p.nameLength)/2)), memory: uint64(p.workingSetPrivate)}
			// The number of a finished process is used again, so compare the start time too.
			if old, ok := r.last[p.id]; ok && old.created == t.created && elapsed > 0 {
				q.cpu = float64(t.cpu-old.cpu) / 1e7 / elapsed
				q.io = float64(t.io-old.io) / elapsed
			}
			first := unsafe.Add(unsafe.Pointer(p), unsafe.Sizeof(*p))
			for _, thread := range unsafe.Slice((*threadInfo)(first), p.threads) {
				now := threadTime{thread.created, thread.kernel + thread.user}
				threads[thread.id] = now
				if old, ok := r.threads[thread.id]; ok && old.created == now.created && elapsed > 0 {
					use := float64(now.cpu-old.cpu) / 1e7 / elapsed
					q.peak = max(q.peak, use)
					if use > 0.9 {
						q.full++
					}
				}
			}
			out = append(out, q)
		}
		if p.next == 0 {
			break
		}
		offset += uintptr(p.next)
	}
	r.last, r.threads, r.at = seen, threads, now
	return out, nil
}

// values reads one counter for all its instances.
func (r *windowsReader) values(name string) map[string]float64 {
	c, ok := r.counters[name]
	if !ok {
		return nil
	}
	const asDouble, moreData = 0x200, 0x800007D2
	type item struct {
		name   *uint16
		status uint32
		_      uint32
		value  float64
	}
	var size, count uint32
	if code, _, _ := pdhValues.Call(c, asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0); code != moreData || size == 0 {
		return nil
	}
	buffer := make([]item, size/uint32(unsafe.Sizeof(item{}))+1)
	if code, _, _ := pdhValues.Call(c, asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buffer[0]))); code != 0 {
		return nil
	}
	out := map[string]float64{}
	for _, i := range buffer[:count] {
		if i.status <= 1 { // valid data, or new data
			out[text(i.name, -1)] = i.value
		}
	}
	return out
}

func first(values map[string]float64, scale float64) float64 {
	for _, v := range values {
		return v / scale
	}
	return -1
}

// text reads a UTF-16 string of n units, or up to its end when n is negative.
func text(p *uint16, n int) string {
	if p == nil {
		return ""
	}
	if n < 0 {
		for n = 0; *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0; n++ {
		}
	}
	return string(utf16.Decode(unsafe.Slice(p, n)))
}
