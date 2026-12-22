package sample

import (
	"math"
	"testing"
)

func TestInsideAContainer(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"cpu.max": "150000 100000\n", "cpu.stat": "usage_usec 5000000\nuser_usec 1\nnr_periods 9\nnr_throttled 8\n",
		"memory.max": "1073741824\n", "memory.current": "1000000000\n", "memory.swap.max": "536870912\n", "memory.swap.current": "134217728\n",
		"memory.stat": "anon 700000000\nfile 200000000\ninactive_file 100000000\nactive_file 50000000\npgmajfault 77\nworkingset_refault_anon 5\n",
	})
	before := readContainer(root)
	if before.cores != 1.5 || before.used != 5_000_000 || before.memory != 1<<30 || before.free != 1<<30-1_000_000_000+150_000_000 {
		t.Fatalf("%+v", before)
	}
	if p := parsePages(before.pages); p.waited != 77 {
		t.Errorf("%+v", p)
	}
	now := before
	now.used += 7_350_000 // in five seconds
	s := Snapshot{Cores: 64, CPU: 0.03, MemTotal: 256 << 30, MemFree: 200 << 30, Commit: 0.2, Deep: Deep{SwapSize: 8 << 30, SwapUsed: 1 << 30, Kernel: 9 << 30}}
	used, ok := s.confine(before, now, 5)
	if !ok || math.Abs(used-1.47) > 1e-9 || math.Abs(s.CPU-0.98) > 1e-9 || s.Cores != 2 || s.MemTotal != 1<<30 || s.MemFree != now.free {
		t.Errorf("%v %v %+v", used, ok, s)
	}
	if want := 1 - float64(now.free+384<<20)/float64(1536<<20); s.SwapSize != 512<<20 || s.SwapUsed != 128<<20 || s.Kernel != 0 || math.Abs(s.Commit-want) > 1e-9 {
		t.Errorf("swap space of the whole computer: %+v, want %v", s, want)
	}
}

// Kubernetes gives containers no swap space, whatever the computer has.
func TestAFullContainerWithoutSwap(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{"memory.max": "1073741824\n", "memory.current": "1063004405\n", "memory.swap.max": "0\n", "memory.swap.current": "0\n", "memory.stat": "inactive_file 1000\n"})
	s := Snapshot{Cores: 8, MemTotal: 64 << 30, MemFree: 50 << 30, Commit: 0.2, Deep: Deep{SwapSize: 8 << 30}}
	c := readContainer(root)
	if s.confine(c, c, 5); s.Commit < 0.98 || s.SwapSize != 0 {
		t.Errorf("%+v", s)
	}
}

func TestOutsideOfAContainer(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no container": {}, "no limits": {"cpu.max": "max 100000\n", "memory.max": "max\n", "memory.current": "5\n"},
		"more than there is": {"cpu.max": "9900000 100000\n", "memory.max": "999999999999999\n"}, "nonsense": {"cpu.max": "0 0", "memory.max": "-1"}, "all cores": {"cpuset.cpus.effective": "0-7\n"},
		"an older computer": {"memory/memory.limit_in_bytes": "9223372036854771712\n", "memory/memory.usage_in_bytes": "8000000000\n", "cpu/cpu.cfs_quota_us": "-1\n", "cpu/cpu.cfs_period_us": "100000\n", "cpuset/cpuset.effective_cpus": "0-7\n"},
	} {
		root := t.TempDir()
		tree(t, root, files)
		s := Snapshot{Cores: 8, CPU: 0.5, MemTotal: 16 << 30, MemFree: 8 << 30}
		c := readContainer(root).within(s.Cores, s.MemTotal)
		if _, ok := s.confine(c, c, 5); ok || s.Cores != 8 || s.CPU != 0.5 || s.MemTotal != 16<<30 || s.MemFree != 8<<30 {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestCertainCoresOnly(t *testing.T) {
	for text, want := range map[string]int{"0": 1, "0-3,8\n": 5, "": 0, "x": 0, "3-1": 0, "2,4,6": 3} {
		if got := countCores(text); got != want {
			t.Errorf("%q: %d", text, got)
		}
	}
	root := t.TempDir()
	tree(t, root, map[string]string{"cgroup.controllers": "cpuset cpu\n", "cpu.max": "200000 100000\n", "cpuset.cpus.effective": "3\n", "memory.events": "low 0\noom 2\noom_kill 2\n"})
	if c := readContainer(root); c.cores != 1 || c.killed != 2 {
		t.Errorf("%+v", c)
	}
}

func TestAnOlderContainer(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"cpu/cpu.cfs_quota_us": "150000\n", "cpu/cpu.cfs_period_us": "100000\n", "cpuacct/cpuacct.usage": "7000000000\n", "cpuset/cpuset.effective_cpus": "0-7\n",
		"memory/memory.limit_in_bytes": "1073741824\n", "memory/memory.usage_in_bytes": "1000000000\n", "memory/memory.stat": "cache 5\npgmajfault 9\ntotal_inactive_file 100000000\n",
	})
	if c := readContainer(root); c.cores != 1.5 || c.used != 7_000_000 || c.memory != 1<<30 || c.free != 1<<30-900_000_000 || c.killed != -1 {
		t.Errorf("%+v", c)
	}
}
