package sample

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestParseMacRusage(t *testing.T) {
	b := make([]byte, macRusageSize)
	for offset, v := range map[int]uint64{16: 1, 24: 2, 48: 4, 72: 5, 80: 6, 144: 7, 152: 8} {
		binary.LittleEndian.PutUint64(b[offset:], v)
	}
	got, ok := parseMacRusage(b)
	if want := (macUsage{ticks: 3, pageIns: 4, memory: 5, started: 6, read: 7, written: 8}); !ok || got != want {
		t.Errorf("got %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := parseMacRusage(b[:100]); ok {
		t.Error("accepted a short buffer")
	}
}

func TestParseMacProcess(t *testing.T) {
	b := make([]byte, macBSDInfoSize)
	b[16], b[17] = 0x34, 0x12
	copy(b[48:], "Google Chrome He")
	if got := parseMacProcess(b); got != (macProcess{"Google Chrome He", 0x1234, time.Unix(0, 0)}) {
		t.Errorf("comm only: %+v", got)
	}
	copy(b[64:], "Google Chrome Helper (Renderer)")
	if got := parseMacProcess(b); got != (macProcess{"Google Chrome Helper (Renderer)", 0x1234, time.Unix(0, 0)}) {
		t.Errorf("name: %+v", got)
	}
	if got := parseMacProcess(b[:50]); got != (macProcess{}) {
		t.Errorf("short buffer: %+v", got)
	}
}

func TestMacName(t *testing.T) {
	for in, want := range map[string]string{
		"Google Chrome Helper (Renderer)": "Google Chrome",
		"Microsoft Edge Helper (Renderer": "Microsoft Edge",
		"Code Helper (GPU)":               "VS Code",
		"mdworker_shared":                 "macOS Spotlight",
		"bad\x1bname":                     "badname",
	} {
		if got := macName(in); got != want {
			t.Errorf("macName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseMacNumber(t *testing.T) {
	// 16 GiB, with the final zero byte that syscall.Sysctl drops.
	if got, ok := parseMacNumber("\x00\x00\x00\x00\x04\x00\x00", 8); !ok || got != 16<<30 {
		t.Errorf("got %d, %v", got, ok)
	}
	if got, ok := parseMacNumber("\x2a\x00\x00\x00", 4); !ok || got != 42 {
		t.Errorf("got %d, %v", got, ok)
	}
	if _, ok := parseMacNumber("\x01\x00", 8); ok {
		t.Error("accepted a wrong size")
	}
}

func TestMacSwap(t *testing.T) {
	b := make([]byte, macSwapSize)
	binary.LittleEndian.PutUint64(b[0:], 4<<30)
	binary.LittleEndian.PutUint64(b[16:], 3<<30)
	total, used, ok := parseMacSwap(string(b[:macSwapSize-1]))
	if !ok || total != 4<<30 || used != 3<<30 {
		t.Fatalf("got %d, %d, %v", total, used, ok)
	}
	if got := macCommit(16<<30, 4<<30, total, used); got != 0.75 {
		t.Errorf("commit %v, want 0.75", got)
	}
	if got := macCommit(16<<30, 1<<30, 0, 0); got != -1 {
		t.Errorf("commit without swap %v, want -1", got)
	}
	if got := macCommit(0, 0, 0, 0); got != -1 {
		t.Errorf("commit without memory %v, want -1", got)
	}
}

func TestLoadOfAMac(t *testing.T) {
	before := macLoad{100, 50, 1000, 0}
	for _, c := range []struct {
		now  macLoad
		want float64
	}{
		{macLoad{160, 80, 1010, 0}, 0.9},
		{macLoad{100, 50, 1100, 0}, 0},
		{before, -1},
		{macLoad{90, 50, 1000, 10}, 1}, // the first counter has begun again from zero
	} {
		if got := c.now.since(before); got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("%v: got %v, want %v", c.now, got, c.want)
		}
	}
}

func TestDisksOfAMac(t *testing.T) {
	before := map[uint64]macDisk{1: {requests: 100, written: 1e9, nanoseconds: 5e9}, 2: {}}
	for name, c := range map[string]struct {
		now           macDisk
		active, looks int
		busy          float64
		delay         time.Duration
	}{
		"overloaded":                       {macDisk{requests: 140, written: 1e9 + 2e6, nanoseconds: 9e9}, 10, 10, 1, 100 * time.Millisecond},
		"many requests in one short burst": {macDisk{requests: 600, written: 2e9, nanoseconds: 45e9}, 2, 10, 0.2, 80 * time.Millisecond},
		"a small write now and then":       {macDisk{requests: 110, written: 1e9 + 4e4, nanoseconds: 5e9 + 2e6}, 10, 10, 0.002, 200 * time.Microsecond},
		"nothing":                          {macDisk{requests: 100, written: 1e9, nanoseconds: 5e9}, 0, 10, 0, 0},
	} {
		s := Snapshot{DiskBusy: -1, DiskDelay: -1, DiskRead: -1, DiskWrite: -1}
		fillMacDisks(&s, before, map[uint64]macDisk{1: c.now, 2: {}, 3: {requests: 9}}, map[uint64]int{1: c.active}, c.looks, 1)
		if s.DiskBusy < c.busy-1e-9 || s.DiskBusy > c.busy+1e-9 || s.DiskDelay-c.delay > time.Microsecond || c.delay-s.DiskDelay > time.Microsecond || s.DiskWrite != float64(c.now.written-1e9) || s.DiskRead != 0 {
			t.Errorf("%s: %v %v, wrote %v", name, s.DiskBusy, s.DiskDelay, s.DiskWrite)
		}
	}
}

func TestWhatAMacHides(t *testing.T) {
	sum := func(all []process, name string) (cores float64) {
		for _, p := range all {
			if p.name == name {
				cores += p.cpu
			}
		}
		return cores
	}
	quiet := []process{{id: 1, name: "Finder"}}
	if got := creditMac(quiet, quiet, 2.5); sum(got, MacOwn) != 2.5 {
		t.Errorf("the system itself was busy: %+v", got)
	}
	busy := append(quiet, process{id: 2, name: "swift-frontend", pace: 1.5})
	if got := creditMac(quiet, busy, 4); sum(got, "swift-frontend") != 4 || sum(got, MacOwn) != 0 {
		t.Errorf("a compiler was busy: %+v", got)
	}
	small := append(quiet, process{id: 2, name: "ls", pace: 0.1})
	if got := creditMac(quiet, small, 3); sum(got, "ls") > 0.11 || sum(got, MacOwn) < 2.8 {
		t.Errorf("a small program was blamed for the system: %+v", got)
	}
	if got := creditMac(quiet, quiet, -1); len(got) != 1 {
		t.Error("nothing was missing")
	}
}
