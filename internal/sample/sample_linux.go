package sample

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// System is what the operating system is called in a sentence.
const System = "Linux"

// ticksPerSecond is USER_HZ, the unit of the times in /proc. It is 100 on every
// common processor, and asking for it would need C.
const ticksPerSecond = 100

type cpuTimes struct {
	busy, total uint64 // ticks, all cores together
	programs    uint64 // the part of busy that programs used, and not interrupts or other virtual machines
	cores       int
}

type diskTimes struct {
	requests uint64 // finished reads and writes
	waited   uint64 // milliseconds those requests took, added up
	busy     uint64 // milliseconds with at least one request under way
	read     uint64 // bytes
	written  uint64
	writes   uint64 // finished writes
}

type processStat struct {
	name    string
	kernel  bool
	parent  int
	threads int
	ticks   uint64
	started uint64
}

type times struct {
	started uint64
	ticks   uint64
	read    int64 // bytes, or -1 when we may not know
	write   int64
}

type linuxReader struct {
	cpu    cpuTimes
	pages  pageCounts
	disks  map[string]diskTimes
	stalls [3]int64 // microseconds of waiting for the processor, memory and disk
	box    container
	killed int64 // programs that the kernel has ended because no memory was left
	last   map[int]times
	before []process // the ones in last, with what they used
	at     time.Time
	deep   *deepReader
	gpu    *graphicsReader
}

func New() (Reader, error) {
	r := &linuxReader{deep: newDeep("/"), gpu: newGraphics("/")}
	if _, err := r.Read(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *linuxReader) Close() error { return nil }

func (r *linuxReader) Read() (Snapshot, error) {
	now := time.Now()
	elapsed := now.Sub(r.at).Seconds()

	text, err := read("/proc/stat")
	if err != nil {
		return Snapshot{}, err
	}
	stat := text
	cpu, ok := parseStat(text)
	if !ok {
		return Snapshot{}, fmt.Errorf("cannot understand /proc/stat")
	}
	s := Snapshot{Time: now.Round(0), Cores: cpu.cores, CPU: -1, Speed: speed(), PageIns: -1, PageOuts: -1, GPU: -1}
	used := 0.0 // by programs, in cores
	if cpu.total > r.cpu.total && cpu.busy >= r.cpu.busy {
		s.CPU = min(float64(cpu.busy-r.cpu.busy)/float64(cpu.total-r.cpu.total), 1)
		used = float64(cpu.programs-min(r.cpu.programs, cpu.programs)) / float64(cpu.total-r.cpu.total) * float64(cpu.cores)
	}
	r.cpu = cpu

	text, err = read("/proc/meminfo")
	if err != nil {
		return Snapshot{}, err
	}
	meminfo := text
	s.MemTotal, s.MemFree, s.Commit = parseMeminfo(text)
	if arc, err := read("/proc/spl/kstat/zfs/arcstats"); err == nil {
		s.MemFree = min(s.MemFree+parseARC(arc), s.MemTotal)
	}

	const groups = "/sys/fs/cgroup"
	box := readContainer(groups).within(s.Cores, s.MemTotal)
	s.SwapSize, s.SwapUsed, s.Kernel, s.Unwritten = parseMemory(meminfo)
	if cores, ok := s.confine(r.box, box, elapsed); ok {
		used = cores
	}
	r.box = box

	text, _ = read("/proc/swaps")
	s.Zram = parseSwaps(text)

	text, _ = read("/proc/vmstat")
	if box.memory > 0 {
		text = box.pages
	}
	killed := box.killed
	if vmstat, _ := read("/proc/vmstat"); box.memory == 0 {
		killed = parseKilled(vmstat)
	}
	if killed >= 0 && r.killed >= 0 && !r.at.IsZero() {
		s.Killed = int(max(killed-r.killed, 0))
	}
	r.killed = killed
	vmstat := text
	pages := parsePages(text)
	if before := r.pages; pages.waited >= 0 && elapsed > 0 && !r.at.IsZero() {
		// The larger one, because one event can appear in both.
		s.PageIns = float64(max(pages.in-before.in, pages.waited-before.waited, 0)) / elapsed
		if pages.out >= 0 { // some kernels do not tell it for a container
			s.PageOuts = float64(max(pages.out-before.out, 0)) / elapsed
		}
	}
	r.pages = pages

	text, _ = read("/proc/diskstats")
	disks := parseDiskstats(text, wholeDisks())
	disk, busy, delay := busiestDisk(r.disks, disks, elapsed)
	s.DiskBusy, s.DiskDelay = busy, delay
	s.DiskRead, s.DiskWrite, s.WriteSize = traffic(r.disks, disks, disk, elapsed)
	if len(disks) > 1 {
		s.Disk = disk
	}
	r.disks = disks

	stalls := "/proc/pressure/%s"
	if box.memory > 0 || box.cores > 0 {
		stalls = groups + "/%s.pressure"
	}
	if box.pages != "" && box.killed < 0 { // cgroup v1 does not tell it
		stalls = "/proc/pressure/%s"
	}
	s.Pressure = r.pressure(stalls, elapsed)

	const much = 0.1 // of memory, and worth another question to every process
	shared := parseShmem(meminfo) >= uint64(much*float64(s.MemTotal))
	all, kernel, err := r.processes(elapsed, shared)
	if err != nil {
		return Snapshot{}, err
	}
	since := elapsed
	if r.at.IsZero() {
		since = 0
	}
	s.GPU, s.Card = r.gpu.read(now, since, all)
	used -= kernel
	for _, p := range all {
		used -= p.cpu
	}
	r.before, all = all, credit(r.before, all, used)
	s.Programs = merge(all, 6)
	s.Blocked = r.deep.turn()
	own := s.Deep
	r.deep.read(&s.Deep, now, since, stat, meminfo, vmstat, disk, busy)
	s.SwapSize, s.SwapUsed, s.Kernel, s.Unwritten = own.SwapSize, own.SwapUsed, own.Kernel, own.Unwritten // of the container, not of the computer
	r.at = now
	return s, nil
}

// pressure asks the kernel how long programs had to wait. Some distributions
// switch this off, and then it returns nil.
func (r *linuxReader) pressure(file string, elapsed float64) *Pressure {
	var now [3]int64
	for i, name := range []string{"cpu", "memory", "io"} {
		text, _ := read(fmt.Sprintf(file, name))
		now[i] = parseStall(text)
	}
	before := r.stalls
	r.stalls = now
	if now[0] < 0 || now[1] < 0 || now[2] < 0 || r.at.IsZero() || elapsed <= 0 {
		return nil
	}
	share := func(i int) float64 { return min(max(float64(now[i]-before[i])/1e6/elapsed, 0), 1) }
	return &Pressure{CPU: share(0), Memory: share(1), Disk: share(2)}
}

// processes reads the process table and returns rates over the elapsed seconds, and how
// many cores the threads of the kernel used. A process that ends while we read it is left out.
func (r *linuxReader) processes(elapsed float64, shared bool) (all []process, kernel float64, err error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, 0, err
	}
	text, _ := read("/proc/uptime")
	up, _ := strconv.ParseFloat(strings.TrimSpace(strings.SplitN(text, " ", 2)[0]), 64)
	pageSize := uint64(os.Getpagesize())
	seen := map[int]times{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		dir := "/proc/" + entry.Name() + "/"
		text, err := read(dir + "stat")
		if err != nil {
			continue
		}
		p, ok := parseProcess(pid, text)
		if !ok {
			continue
		}
		if p.kernel {
			seen[pid] = times{started: p.started, ticks: p.ticks}
			if old, ok := r.last[pid]; ok && old.started == p.started && elapsed > 0 {
				kernel += float64(p.ticks-min(old.ticks, p.ticks)) / ticksPerSecond / elapsed
			}
			continue
		}
		stat := text
		text, err = read(dir + "statm")
		if err != nil {
			continue
		}
		q := process{id: uint64(pid), parent: uint64(p.parent), born: int64(p.started), name: display(p.name), memory: parseStatm(text, pageSize)}

		if shared {
			text, _ := read(dir + "status")
			q.shared = parseShared(text)
		}
		t := times{started: p.started, ticks: p.ticks, read: -1, write: -1}
		// Only the owner of a process may read its traffic.
		if text, err := read(dir + "io"); err == nil {
			t.read, t.write = parseIO(text)
		}
		seen[pid] = t
		q.faults = r.deep.process(pid, stat, t, elapsed)
		// The number of a finished process is used again, so compare the start time too.
		old, ok := r.last[pid]
		if !ok || old.started != t.started { // it began after the last reading, so all of this is new
			old = times{}
			if age := up - float64(t.started)/ticksPerSecond; age >= 0 {
				q.pace = pace(float64(t.ticks)/ticksPerSecond, age, p.threads)
			}
		}
		if r.last != nil && elapsed > 0 {
			if t.ticks >= old.ticks {
				q.cpu = float64(t.ticks-old.ticks) / ticksPerSecond / elapsed
			}
			if old.read >= 0 && t.read >= old.read && t.write >= old.write {
				q.read, q.write = float64(t.read-old.read)/elapsed, float64(t.write-old.write)/elapsed
			}
		}
		q.peak = q.cpu
		all = append(all, q)
	}
	r.last = seen
	return all, kernel, nil
}

func read(path string) (string, error) {
	b, err := os.ReadFile(path)
	return string(b), err
}

// wholeDisks lists the disks. /sys/block has no entries for partitions.
func wholeDisks() map[string]bool {
	entries, _ := os.ReadDir("/sys/block")
	out := map[string]bool{}
	for _, e := range entries {
		if isDisk(e.Name()) {
			out[e.Name()] = true
		}
	}
	return out
}

// isDisk leaves out devices in memory, files used as disks, and layers on top
// of other disks, which would count the same traffic again.
func isDisk(name string) bool {
	for _, prefix := range []string{"loop", "ram", "zram", "dm-", "md", "sr", "fd"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return true
}

// speed is the clock of the fastest core relative to the nominal one: idle cores
// run slowly on purpose, while heat slows down all of them. It is -1 when the
// system does not tell the nominal clock. The highest clock would be a bad
// substitute, because a healthy processor under load never reaches it on all cores.
func speed() float64 {
	dirs, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq")
	fastest := -1.0
	for _, dir := range dirs {
		current, _ := read(dir + "/scaling_cur_freq")
		base, _ := read(dir + "/base_frequency")
		fastest = max(fastest, relativeSpeed(current, base))
	}
	return fastest
}

// ------------------------------------------------------------------ parsing

func relativeSpeed(current, base string) float64 {
	now, nominal := number(current), number(base)
	if now == 0 || nominal == 0 {
		return -1
	}
	return float64(now) / float64(nominal)
}

func number(text string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	return n
}

// parseStat reads the processor times from /proc/stat. Waiting for the disk
// counts as idle. Guest time is already part of user time.
func parseStat(text string) (cpuTimes, bool) {
	var t cpuTimes
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		if f[0] != "cpu" {
			t.cores++
			continue
		}
		for i := 1; i < len(f) && i <= 8; i++ { // user nice system idle iowait irq softirq steal
			t.total += number(f[i])
			if i != 4 && i != 5 {
				t.busy += number(f[i])
			}
			if i <= 3 {
				t.programs += number(f[i])
			}
		}
	}
	return t, t.total > 0 && t.cores > 0
}

// parseMeminfo returns total and available bytes, and how much of memory and
// swap together is in use. Committed_AS says little on Linux, because programs
// reserve far more than they ever touch.
func parseMeminfo(text string) (total, available uint64, commit float64) {
	m := map[string]uint64{}
	for _, line := range strings.Split(text, "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			m[strings.TrimSuffix(f[0], ":")] = number(f[1]) * 1024
		}
	}
	total = m["MemTotal"]
	if total == 0 {
		return 0, 0, -1
	}
	available, ok := m["MemAvailable"]
	if !ok { // before Linux 3.14: free memory and what is only a copy of the disk
		available = m["MemFree"] + m["Buffers"] + m["Cached"] + m["SReclaimable"]
		available -= min(available, m["Shmem"])
	}
	available = min(available, total)
	all := total + m["SwapTotal"]
	commit = 1 - float64(min(available+m["SwapFree"], all))/float64(all)
	return total, available, commit
}

// parseARC returns the bytes that the cache of ZFS gives back when somebody needs them.
// Linux counts them as used.
func parseARC(text string) uint64 {
	m := map[string]uint64{}
	for _, line := range strings.Split(text, "\n") {
		if f := strings.Fields(line); len(f) == 3 { // name, type, value
			m[f[0]] = number(f[2])
		}
	}
	return m["size"] - min(m["c_min"], m["size"])
}

type pageCounts struct {
	in, out int64 // pages that came back from swap, and that went there
	waited  int64 // times that a program had to wait for any page from disk
}

func parsePages(text string) pageCounts {
	c := pageCounts{-1, -1, -1}
	for _, line := range strings.Split(text, "\n") {
		switch name, value, _ := strings.Cut(line, " "); name {
		case "pswpin":
			c.in = int64(number(value))
		case "pswpout":
			c.out = int64(number(value))
		case "pgmajfault":
			c.waited = int64(number(value))
		}
	}
	return c
}

// parseSwaps tells whether all swap space in use is compressed memory.
func parseSwaps(text string) bool {
	zram := false
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line) // name, type, size, used, priority
		if len(f) != 5 || number(f[3]) == 0 {
			continue
		}
		if !strings.HasPrefix(f[0], "/dev/zram") {
			return false
		}
		zram = true
	}
	return zram
}

// parseStall reads the total time in which at least one program was waiting, in
// microseconds, from a line like
//
//	some avg10=0.12 avg60=0.05 avg300=0.01 total=123456
func parseStall(text string) int64 {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "some" {
			continue
		}
		if total, ok := strings.CutPrefix(f[len(f)-1], "total="); ok {
			if n, err := strconv.ParseInt(total, 10, 64); err == nil {
				return n
			}
		}
	}
	return -1
}

const sector = 512 // the unit of /proc/diskstats, whatever the disk uses itself

func parseDiskstats(text string, whole map[string]bool) map[string]diskTimes {
	out := map[string]diskTimes{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 14 || !whole[f[2]] {
			continue
		}
		out[f[2]] = diskTimes{
			requests: number(f[3]) + number(f[7]),
			waited:   number(f[6]) + number(f[10]),
			busy:     number(f[12]),
			read:     number(f[5]) * sector,
			written:  number(f[9]) * sector,
			writes:   number(f[7]),
		}
	}
	return out
}

// busiestDisk returns which disk was the busiest, how busy it was and how long one of its
// requests took, or "" and -1 for both without a disk to compare.
func busiestDisk(before, after map[string]diskTimes, elapsed float64) (string, float64, time.Duration) {
	disk, busy, delay := "", -1.0, time.Duration(-1)
	for name, now := range after {
		old, ok := before[name]
		// A counter that went back has started again from zero.
		if !ok || elapsed <= 0 || now.busy < old.busy || now.waited < old.waited || now.requests < old.requests {
			continue
		}
		// Of two disks that are equally busy, always take the same one.
		if share := min(float64(now.busy-old.busy)/1000/elapsed, 1); share > busy || share == busy && name < disk {
			disk, busy, delay = name, share, 0
			if n := now.requests - old.requests; n > 0 {
				delay = time.Duration(float64(now.waited-old.waited) / float64(n) * float64(time.Millisecond))
			} else { // whoever waits has waited at least that long, and nothing has come back yet
				delay = time.Duration(share * elapsed * float64(time.Second))
			}
		}
	}
	return disk, busy, delay
}

// traffic returns the bytes per second that one disk read and wrote, and the bytes of a
// usual write or 0.
func traffic(before, after map[string]diskTimes, disk string, elapsed float64) (read, written, size float64) {
	old, known := before[disk]
	now, there := after[disk]
	if !known || !there || elapsed <= 0 || now.read < old.read || now.written < old.written {
		return -1, -1, 0
	}
	if now.writes > old.writes {
		size = float64(now.written-old.written) / float64(now.writes-old.writes)
	}
	return float64(now.read-old.read) / elapsed, float64(now.written-old.written) / elapsed, size
}

// parseProcess reads /proc/<pid>/stat. The name is in parentheses and may
// contain spaces and parentheses itself, so it ends at the last ')'.
func parseProcess(pid int, text string) (processStat, bool) {
	start, end := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
	if start < 0 || end < start {
		return processStat{}, false
	}
	f := strings.Fields(text[end+1:]) // f[0] is the third field, the state
	if len(f) < 20 {
		return processStat{}, false
	}
	return processStat{
		name:    text[start+1 : end],
		kernel:  pid == 2 || number(f[1]) == 2,
		parent:  int(number(f[1])),
		threads: int(number(f[17])),
		ticks:   number(f[11]) + number(f[12]),
		started: number(f[19]),
	}, true
}

// parseStatm returns the resident memory that is not shared with anybody.
func parseStatm(text string, pageSize uint64) uint64 {
	f := strings.Fields(text)
	if len(f) < 3 {
		return 0
	}
	resident, shared := number(f[1]), number(f[2])
	return (resident - min(shared, resident)) * pageSize
}

// parseShared returns the memory that a process shares with others, such as the buffers of a
// database. Every one of its processes shows all of it.
func parseShared(status string) uint64 {
	for _, line := range strings.Split(status, "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "RssShmem:" {
			return number(f[1]) << 10
		}
	}
	return 0
}

// parseShmem returns all shared memory and everything in file systems that live in memory.
func parseShmem(meminfo string) uint64 {
	for _, line := range strings.Split(meminfo, "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "Shmem:" {
			return number(f[1]) << 10
		}
	}
	return 0
}

// parseKilled returns how many programs the kernel has ended since the start because no
// memory was left, or -1.
func parseKilled(vmstat string) int64 {
	for _, line := range strings.Split(vmstat, "\n") {
		if n, ok := strings.CutPrefix(line, "oom_kill "); ok {
			return int64(number(n))
		}
	}
	return -1
}

// parseIO returns the bytes that a program caused to be read from the disk and
// written to it. The cache in memory does not count.
func parseIO(text string) (read, written int64) {
	for _, line := range strings.Split(text, "\n") {
		switch name, value, _ := strings.Cut(line, ":"); name {
		case "read_bytes":
			read = int64(number(value))
		case "write_bytes":
			written = int64(number(value))
		}
	}
	return read, written
}
