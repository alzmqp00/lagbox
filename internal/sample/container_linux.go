package sample

import (
	"math"
	"strconv"
	"strings"
)

// container is what a container may use and has used. /proc shows the whole computer in there
// as well, so without this lagbox would say that nothing is overloaded while the programs
// around it have used up all that they may have.
//
// The files are those of cgroup v2. At the top of the tree they exist only inside a container,
// because there its own group is the top.
type container struct {
	cores  float64 // that it may use, or 0 without a limit
	used   int64   // microseconds of processor time so far, or -1
	memory uint64  // bytes that it may use, or 0 without a limit
	free   uint64  // of those
	swap   uint64  // bytes of swap space that it may use besides, which is often none
	moved  uint64  // of those in use
	killed int64   // programs that were ended because no memory was left, or -1
	pages  string  // memory.stat, which has the lines of /proc/vmstat that matter
}

func readContainer(root string) container {
	file := func(name string) string {
		text, _ := read(root + "/" + name)
		return text
	}
	if file("cgroup.controllers") == "" && file("memory/memory.limit_in_bytes") != "" {
		return readOldContainer(file)
	}
	c := container{cores: coreLimit(file("cpu.max")), used: -1}
	if n := countCores(file("cpuset.cpus.effective")); n > 0 && (c.cores == 0 || float64(n) < c.cores) {
		c.cores = float64(n)
	}
	c.killed = -1
	for _, line := range strings.Split(file("memory.events"), "\n") {
		if n, ok := strings.CutPrefix(line, "oom_kill "); ok {
			c.killed, _ = strconv.ParseInt(n, 10, 64)
		}
	}
	for _, line := range strings.Split(file("cpu.stat"), "\n") {
		if n, ok := strings.CutPrefix(line, "usage_usec "); ok {
			c.used, _ = strconv.ParseInt(n, 10, 64)
		}
	}
	if c.memory = number(file("memory.max")); c.memory > 0 { // "max" is no number
		c.pages = file("memory.stat")
		c.free = c.memory - min(number(file("memory.current")), c.memory)
		for _, line := range strings.Split(c.pages, "\n") { // copies of files, which can go at any time
			switch name, value, _ := strings.Cut(line, " "); name {
			case "active_file", "inactive_file":
				c.free += number(value)
			}
		}
		c.free = min(c.free, c.memory)
		c.moved = number(file("memory.swap.current"))
		if c.swap = number(file("memory.swap.max")); strings.HasPrefix(file("memory.swap.max"), "max") {
			c.swap = math.MaxUint64 // as much as the computer has
		}
	}
	return c
}

// readOldContainer is for cgroup v1, which Red Hat Enterprise Linux 8 and other older systems
// use. Outside of a container the limits there are larger than any computer. This follows the
// documentation of the kernel; it has not been tried on such a system.
func readOldContainer(file func(string) string) container {
	c := container{used: -1, killed: -1}
	if quota, period := number(file("cpu/cpu.cfs_quota_us")), number(file("cpu/cpu.cfs_period_us")); quota > 0 && period > 0 { // -1 is no number
		c.cores = float64(quota) / float64(period)
	}
	if n := countCores(file("cpuset/cpuset.effective_cpus")); n > 0 && (c.cores == 0 || float64(n) < c.cores) {
		c.cores = float64(n)
	}
	if used := file("cpuacct/cpuacct.usage"); used != "" {
		c.used = int64(number(used) / 1000) // it is in nanoseconds
	}
	c.memory = number(file("memory/memory.limit_in_bytes"))
	c.free = c.memory - min(number(file("memory/memory.usage_in_bytes")), c.memory)
	c.pages = file("memory/memory.stat")
	for _, line := range strings.Split(c.pages, "\n") {
		switch name, value, _ := strings.Cut(line, " "); name {
		case "total_active_file", "total_inactive_file":
			c.free += number(value)
		}
	}
	c.free = min(c.free, c.memory)
	return c
}

// countCores reads a list such as "0-3,8".
func countCores(text string) int {
	n := 0
	for _, part := range strings.Split(strings.TrimSpace(text), ",") {
		first, last, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(first)
		if err != nil {
			return 0
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(last); err != nil || b < a {
				return 0
			}
		}
		n += b - a + 1
	}
	return n
}

// coreLimit reads "150000 100000": so many microseconds in each period of so many.
func coreLimit(text string) float64 {
	f := strings.Fields(text)
	if len(f) != 2 || number(f[0]) == 0 || number(f[1]) == 0 {
		return 0
	}
	return float64(number(f[0])) / float64(number(f[1]))
}

// within forgets limits that are none, because the computer has no more than that. Outside of
// a container some of the files are there as well.
func (c container) within(cores int, memory uint64) container {
	if c.cores >= float64(cores) {
		c.cores = 0
	}
	if c.memory >= memory {
		c.memory, c.pages, c.killed = 0, "", -1
	}
	return c
}

// confine makes a snapshot of the whole computer one of the container. It returns how many
// cores the programs in it have used, if that is known.
func (s *Snapshot) confine(before, now container, elapsed float64) (used float64, ok bool) {
	if now.memory > 0 {
		s.MemTotal, s.MemFree = now.memory, min(s.MemFree, now.free)
		s.SwapSize = min(now.swap, s.SwapSize)
		s.SwapUsed = min(now.moved, s.SwapSize)
		s.Commit = 1 - float64(s.MemFree+s.SwapSize-s.SwapUsed)/float64(s.MemTotal+s.SwapSize)
		s.Kernel, s.Unwritten = 0, 0 // of the whole computer, which nobody in here can change
	}
	if now.cores == 0 {
		return 0, false
	}
	s.Cores, s.CPU = max(int(math.Ceil(now.cores)), 1), -1
	if before.used < 0 || now.used < before.used || elapsed <= 0 {
		return 0, false
	}
	used = float64(now.used-before.used) / 1e6 / elapsed
	s.CPU = min(used/now.cores, 1)
	return used, true
}
