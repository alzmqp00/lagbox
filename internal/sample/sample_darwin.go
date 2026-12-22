package sample

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// System is what the operating system is called in a sentence.
const System = "macOS"

// Without C there is no libproc, so proc_info is called directly. Apple does not
// promise that this stays as it is. Numbers from bsd/sys/proc_info_private.h,
// bsd/sys/proc_info.h and bsd/sys/resource.h of xnu.
const (
	sysProcInfo  = 336 // SYS_PROC_INFO
	callListPids = 1   // PROC_INFO_CALL_LISTPIDS
	callPidInfo  = 2   // PROC_INFO_CALL_PIDINFO
	callRusage   = 9   // PROC_INFO_CALL_PIDRUSAGE
	allPids      = 1   // PROC_ALL_PIDS
	bsdInfo      = 3   // PROC_PIDTBSDINFO
	rusageV2     = 2   // RUSAGE_INFO_V2
)

type darwinReader struct {
	tickRate float64 // ticks of processor time per second, 0 when unknown
	last     map[int32]macUsage
	before   []process // the ones in last, with what they used
	at       time.Time
	host     *host
	load     macLoad
	pages    macPages
	disks    *diskWatch
}

func New() (Reader, error) {
	r := &darwinReader{host: askHost()}
	// A program translated by Rosetta does not see the same clock as the kernel,
	// so it cannot know the unit of the processor times.
	if translated, ok := sysctlNumber("sysctl.proc_translated", 4); !ok || translated == 0 {
		if rate, ok := sysctlNumber("hw.tbfrequency", 8); ok {
			r.tickRate = float64(rate)
		}
	}
	r.disks = watchDisks(r.host)
	if _, err := r.Read(); err != nil {
		r.disks.close()
		return nil, err
	}
	return r, nil
}

func (r *darwinReader) Close() error {
	r.disks.close()
	return nil
}

func (r *darwinReader) Read() (Snapshot, error) {
	s := Snapshot{Cores: runtime.NumCPU(), CPU: -1, Speed: -1, Commit: -1, PageIns: -1, PageOuts: -1, GPU: -1, DiskBusy: -1, DiskDelay: -1, DiskRead: -1, DiskWrite: -1}

	now := time.Now()
	elapsed := now.Sub(r.at).Seconds()
	first := r.at.IsZero()
	if load, ok := r.host.load(); ok {
		if !first {
			s.CPU = load.since(r.load)
		}
		r.load = load
	}

	// The kernel's own figure for available memory, in percent. Free pages alone
	// would be far too low, so without it memory stays unknown.
	total, ok := sysctlNumber("hw.memsize", 8)
	level, known := sysctlNumber("kern.memorystatus_level", 4)
	if ok && known && level <= 100 {
		s.MemTotal, s.MemFree = total, total/100*level
		if value, err := syscall.Sysctl("vm.swapusage"); err == nil {
			if swapTotal, swapUsed, ok := parseMacSwap(value); ok {
				s.Commit = macCommit(total, s.MemFree, swapTotal, swapUsed)
				s.SwapSize, s.SwapUsed = swapTotal, swapUsed
			}
		}
	}
	// The colour that Activity Monitor shows. The free memory alone says little: a
	// fifth of it was still "free" while programs waited for the swap file.
	if alarm, ok := sysctlNumber("kern.memorystatus_vm_pressure_level", 4); ok {
		s.Alarm = int(alarm)
	}
	pages, swapKnown := r.host.memory()
	if swapKnown && !first && elapsed > 0 {
		s.PageIns = float64(pages.in-min(r.pages.in, pages.in)) / elapsed
		s.PageOuts = float64(pages.out-min(r.pages.out, pages.out)) / elapsed
	}
	r.pages = pages
	if !first && elapsed > 0 {
		r.disks.take(&s, elapsed)
	}
	s.GPU = r.host.graphics()
	if r.host.heat() >= heavyHeat {
		s.Power = &Power{Hot: 1}
	}
	var disk syscall.Statfs_t
	if syscall.Statfs("/", &disk) == nil {
		s.SystemFree, s.SystemSize = disk.Bavail*uint64(disk.Bsize), disk.Blocks*uint64(disk.Bsize)
	}

	pids, err := listPids()
	if err != nil {
		return Snapshot{}, err
	}
	seen := map[int32]macUsage{}
	var all []process
	var pageIns uint64
	compared := false
	for _, pid := range pids {
		// Fails for processes of other users and for those that just ended.
		who, usage, ok := inspect(pid)
		if !ok {
			continue
		}
		seen[pid] = usage
		p := process{id: uint64(pid), parent: who.parent, born: int64(usage.started), name: macName(who.name), memory: usage.memory}
		// The number of a finished process is used again, so compare the start time too.
		old, ok := r.last[pid]
		if !ok || old.started != usage.started { // it began after the last reading, so all of this is new
			old = macUsage{}
			if age := now.Sub(who.started).Seconds(); r.tickRate > 0 && age >= 0 {
				p.pace = pace(float64(usage.ticks)/r.tickRate, age, s.Cores)
			}
		}
		if r.last != nil && elapsed > 0 {
			compared = true
			if r.tickRate > 0 && usage.ticks >= old.ticks {
				p.cpu = float64(usage.ticks-old.ticks) / r.tickRate / elapsed
			}
			if usage.read >= old.read && usage.written >= old.written {
				p.read, p.write = float64(usage.read-old.read)/elapsed, float64(usage.written-old.written)/elapsed
			}
			if usage.pageIns >= old.pageIns {
				pageIns += usage.pageIns - old.pageIns
			}
		}
		p.peak = p.cpu
		all = append(all, p)
	}
	if len(all) == 0 {
		return Snapshot{}, fmt.Errorf("cannot read any process")
	}
	// Only the processes we can see, so the true figure is this or higher.
	if compared && !swapKnown {
		s.PageIns = float64(pageIns) / elapsed
	}
	if s.CPU >= 0 && r.tickRate > 0 {
		missing := s.CPU * float64(s.Cores)
		for _, p := range all {
			missing -= p.cpu
		}
		r.before, all = all, creditMac(r.before, all, missing)
	}
	s.Time, s.Programs = now.Round(0), merge(all, 6)
	r.last, r.at = seen, now
	return s, nil
}

func sysctlNumber(name string, size int) (uint64, bool) {
	value, err := syscall.Sysctl(name)
	if err != nil {
		return 0, false
	}
	return parseMacNumber(value, size)
}

func listPids() ([]int32, error) {
	for n := 2048; n <= 1<<20; n *= 2 {
		pids := make([]int32, n)
		size := uintptr(n) * unsafe.Sizeof(pids[0])
		written, _, errno := syscall.Syscall6(sysProcInfo, callListPids, allPids, 0, 0, uintptr(unsafe.Pointer(&pids[0])), size)
		if errno != 0 {
			return nil, fmt.Errorf("cannot list the processes: %w", errno)
		}
		if written < size { // a full buffer may mean that some are missing
			return pids[:written/unsafe.Sizeof(pids[0])], nil
		}
	}
	return nil, fmt.Errorf("cannot list the processes: there are too many")
}

// inspect returns the name and the counters of one process. It never asks for
// its arguments or its path.
func inspect(pid int32) (macProcess, macUsage, bool) {
	if pid <= 0 {
		return macProcess{}, macUsage{}, false
	}
	var info [macBSDInfoSize]byte
	n, _, errno := syscall.Syscall6(sysProcInfo, callPidInfo, uintptr(pid), bsdInfo, 0, uintptr(unsafe.Pointer(&info[0])), uintptr(len(info)))
	if errno != 0 || n != macBSDInfoSize {
		return macProcess{}, macUsage{}, false
	}
	var raw [macRusageSize]byte
	if _, _, errno := syscall.Syscall6(sysProcInfo, callRusage, uintptr(pid), rusageV2, 0, uintptr(unsafe.Pointer(&raw[0])), 0); errno != 0 {
		return macProcess{}, macUsage{}, false
	}
	usage, ok := parseMacRusage(raw[:])
	return parseMacProcess(info[:]), usage, ok
}
