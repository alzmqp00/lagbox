package sample

import (
	"fmt"
	"runtime"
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
	kernel32     = syscall.NewLazyDLL("kernel32.dll") // these two are part of every process already
	ntdll        = syscall.NewLazyDLL("ntdll.dll")
	memoryState  = kernel32.NewProc("GlobalMemoryStatusEx")
	systemTime   = kernel32.NewProc("GetSystemTimeAsFileTime")
	groupCount   = kernel32.NewProc("GetActiveProcessorGroupCount")
	systemInfo   = ntdll.NewProc("NtQuerySystemInformation")
	systemInfoEx = ntdll.NewProc("NtQuerySystemInformationEx")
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
	read    int64 // bytes
	write   int64
	faults  uint32 // pages that it had to wait for, ever
	asked   int64  // requests to files and devices, ever
}

type windowsReader struct {
	beside  *beside
	disks   map[int]diskCounters
	drives  drives
	pages   pageCounters
	last    map[uintptr]times
	before  []process // the ones in last, with what they used
	threads map[uintptr]threadTime
	cores   int
	idle    int64 // of all cores together
	total   int64
	at      time.Duration
	buffer  []byte
}

func New() (Reader, error) {
	runAtFullSpeed()
	r := &windowsReader{buffer: make([]byte, 1<<20)}
	if _, err := r.processes(); err != nil {
		return nil, err
	}
	r.busy()
	r.disks, r.drives = askDisks(), findDrives()
	r.pages, _ = askPages()
	r.beside = askBeside()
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
	r.beside.close()
	return nil
}

func (r *windowsReader) Read() (Snapshot, error) {
	before := r.at
	done := timed("programs")
	all, err := r.processes()
	done()
	if err != nil {
		return Snapshot{}, err
	}
	elapsed := (r.at - before).Seconds()
	busy := r.busy()
	s := Snapshot{Time: time.Now().Round(0), Cores: r.cores, CPU: busy, Speed: -1, GPU: -1, PageIns: -1, PageOuts: -1}

	done = timed("disks")
	disks := askDisks()
	done()
	busiest := compareDisks(r.disks, disks, &s)
	if len(disks) > 1 {
		s.Disk = r.drives.names[busiest]
	}
	page := readDelay(r.disks, disks, r.drives.pages)
	if !sameKeys(r.disks, disks) {
		r.drives = findDrives() // one was plugged in or removed
	}
	r.disks = disks
	if pages, ok := askPages(); ok {
		s.PageIns = float64(pages.pagesRead-r.pages.pagesRead) / elapsed
		s.PageOuts = float64(pages.pagesOut-r.pages.pagesOut) / elapsed
		// A program that needs a page from disk stands still until it is there. Loading
		// a program takes few large reads, a lack of memory causes many small ones.
		if s.DiskDelay >= 0 {
			reads := float64(pages.reads-r.pages.reads) / elapsed
			s.Pressure = &Pressure{CPU: -1, Memory: min(reads*page.Seconds(), 1), Disk: -1}
		}
		r.pages = pages
	}
	m := struct {
		size, load                                                       uint32
		total, free, pageTotal, pageFree, virtualTotal, virtualFree, ext uint64
	}{size: 64}
	if ok, _, callErr := memoryState.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return s, callErr
	}
	s.MemTotal, s.MemFree, s.Commit = m.total, m.free, -1
	s.CommitLimit = m.pageTotal
	if m.pageTotal > 0 {
		s.Commit = 1 - float64(m.pageFree)/float64(m.pageTotal)
	}

	// Everything above needs only the kernel. The rest may be late.
	if a, ok := r.beside.ask(question{s, all, busiest, disks}); ok {
		s.Speed, s.GPU, s.Hung, s.Deep = a.speed, a.gpu, a.hung, a.deep
		for i := range all {
			all[i].ports = a.ports[all[i].id]
		}
		for i, use := range a.gpuOf {
			all[i].gpu = use
		}
		if s.CPU >= 0 {
			missing := s.CPU*float64(s.Cores) - a.interrupts // which belong to no program
			for _, p := range all {
				missing -= p.cpu
			}
			r.before, all = all, credit(r.before, all, missing)
		}
	}
	s.Programs = merge(all, 6)
	return s, nil
}

func sameKeys(a, b map[int]diskCounters) bool {
	for n := range a {
		if _, ok := b[n]; !ok {
			return false
		}
	}
	return len(a) == len(b)
}

// busy is the share of processor time that was used since the last call. It uses
// no clock: a computer that sleeps for a night is not busy, although time passes.
func (r *windowsReader) busy() float64 {
	cores := coreUse()
	if len(cores) == 0 {
		r.cores = runtime.NumCPU()
		return -1
	}
	r.cores = len(cores)
	var idle, total int64
	for _, c := range cores {
		idle += c.idle
		total += c.kernel + c.user // the time of the kernel includes the idle time
	}
	passed, unused := total-r.total, idle-r.idle
	r.total, r.idle = total, idle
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
	var wall int64 // now, as in the times when programs began
	systemTime.Call(uintptr(unsafe.Pointer(&wall)))
	seen := make(map[uintptr]times, len(r.last))
	threads := make(map[uintptr]threadTime, len(r.threads))
	var out []process
	for offset := uintptr(0); ; {
		p := (*processInfo)(unsafe.Pointer(&r.buffer[offset]))
		t := times{created: p.created, cpu: p.user + p.kernel, read: p.bytesRead, write: p.bytesWritten, faults: p.hardFaults, asked: p.reads + p.writes + p.others}
		if p.id != 0 { // number 0 stands for the time that nobody uses
			seen[p.id] = t
			q := process{id: uint64(p.id), parent: uint64(p.parent), born: p.created, name: display(text(p.name, int(p.nameLength)/2)), memory: uint64(p.workingSetPrivate), reserved: uint64(p.private)}
			// The number of a finished process is used again, so compare the start time too.
			old, ok := r.last[p.id]
			if !ok || old.created != t.created { // it began after the last reading, so all of this is new
				old = times{}
				q.pace = pace(float64(t.cpu)/1e7, float64(wall-t.created)/1e7, int(p.threads))
			}
			if r.last != nil && elapsed > 0 {
				q.cpu = float64(t.cpu-old.cpu) / 1e7 / elapsed
				q.read, q.write = float64(t.read-old.read)/elapsed, float64(t.write-old.write)/elapsed
				q.faults = float64(t.faults-old.faults) / elapsed // the count wraps around
				q.requests = float64(t.asked-old.asked) / elapsed
			}
			first := unsafe.Add(unsafe.Pointer(p), unsafe.Sizeof(*p))
			for _, thread := range unsafe.Slice((*threadInfo)(first), p.threads) {
				now := threadTime{thread.created, thread.kernel + thread.user}
				threads[thread.id] = now
				old, ok := r.threads[thread.id]
				if !ok || old.created != now.created {
					old = threadTime{}
				}
				if r.last != nil && elapsed > 0 {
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
