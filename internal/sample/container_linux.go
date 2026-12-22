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
	pages  string  // memory.stat, which has the lines of /proc/vmstat that matter
}

func readContainer(root string) container {
	file := func(name string) string {
		text, _ := read(root + "/" + name)
		return text
	}
	c := container{cores: coreLimit(file("cpu.max")), used: -1}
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
	}
	return c
}

// coreLimit reads "150000 100000": so many microseconds in each period of so many.
func coreLimit(text string) float64 {
	f := strings.Fields(text)
	if len(f) != 2 || number(f[0]) == 0 || number(f[1]) == 0 {
		return 0
	}
	return float64(number(f[0])) / float64(number(f[1]))
}

// confine makes a snapshot of the whole computer one of the container. It returns how many
// cores the programs in it have used, if that is known.
func (s *Snapshot) confine(before, now container, elapsed float64) (used float64, ok bool) {
	if now.memory > 0 && now.memory < s.MemTotal {
		s.MemTotal, s.MemFree = now.memory, min(s.MemFree, now.free)
	}
	if now.cores == 0 || now.cores >= float64(s.Cores) {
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
