package sample

import (
	"math"
	"testing"
)

func TestInsideAContainer(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"cpu.max": "150000 100000\n", "cpu.stat": "usage_usec 5000000\nuser_usec 1\nnr_periods 9\nnr_throttled 8\n",
		"memory.max": "1073741824\n", "memory.current": "1000000000\n",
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
	s := Snapshot{Cores: 64, CPU: 0.03, MemTotal: 256 << 30, MemFree: 200 << 30}
	used, ok := s.confine(before, now, 5)
	if !ok || math.Abs(used-1.47) > 1e-9 || math.Abs(s.CPU-0.98) > 1e-9 || s.Cores != 2 || s.MemTotal != 1<<30 || s.MemFree != now.free {
		t.Errorf("%v %v %+v", used, ok, s)
	}
}

func TestOutsideOfAContainer(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no container": {}, "no limits": {"cpu.max": "max 100000\n", "memory.max": "max\n", "memory.current": "5\n"},
		"more than there is": {"cpu.max": "9900000 100000\n", "memory.max": "999999999999999\n"}, "nonsense": {"cpu.max": "0 0", "memory.max": "-1"},
	} {
		root := t.TempDir()
		tree(t, root, files)
		c := readContainer(root)
		s := Snapshot{Cores: 8, CPU: 0.5, MemTotal: 16 << 30, MemFree: 8 << 30}
		if _, ok := s.confine(c, c, 5); ok || s.Cores != 8 || s.CPU != 0.5 || s.MemTotal != 16<<30 || s.MemFree != 8<<30 {
			t.Errorf("%s: %+v", name, s)
		}
	}
}
