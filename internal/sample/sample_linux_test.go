package sample

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseStat(t *testing.T) {
	text := "cpu  100 20 30 800 40 5 5 10 7 0\ncpu0 50 10 15 400 20 2 3 5 3 0\ncpu1 50 10 15 400 20 3 2 5 4 0\nintr 12345\nctxt 999\n"
	got, ok := parseStat(text)
	if want := (cpuTimes{busy: 170, total: 1010, programs: 150, cores: 2}); !ok || got != want {
		t.Fatalf("got %+v %v, want %+v", got, ok, want)
	}
	if _, ok := parseStat(""); ok {
		t.Error("an empty file was accepted")
	}
}

func TestParseMeminfo(t *testing.T) {
	for _, c := range []struct {
		name             string
		text             string
		total, available uint64 // in kB
		commit           float64
	}{
		{"with swap", "MemTotal:       16000 kB\nMemFree:         1000 kB\nMemAvailable:    4000 kB\nSwapTotal:       4000 kB\nSwapFree:        1000 kB\nCommitted_AS:   90000 kB\n", 16000, 4000, 0.75},
		{"without swap", "MemTotal:       16000 kB\nMemAvailable:    4000 kB\nSwapTotal:          0 kB\nSwapFree:           0 kB\n", 16000, 4000, 0.75},
		{"no MemAvailable", "MemTotal: 16000 kB\nMemFree: 1000 kB\nBuffers: 500 kB\nCached: 3000 kB\nSReclaimable: 500 kB\nShmem: 1000 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n", 16000, 4000, 0.75},
		{"empty", "", 0, 0, -1},
	} {
		total, available, commit := parseMeminfo(c.text)
		if total != c.total*1024 || available != c.available*1024 || math.Abs(commit-c.commit) > 1e-9 {
			t.Errorf("%s: got %d %d %v", c.name, total, available, commit)
		}
	}
}

func TestParsePages(t *testing.T) {
	for text, want := range map[string]pageCounts{
		"pgpgin 5000\npswpin 30\npswpout 90\npgfault 100000\npgmajfault 12\n": {30, 90, 12},
		"nr_free_pages 100\npgmajfault 7\n":                                   {-1, -1, 7},
		"":                                                                    {-1, -1, -1},
	} {
		if got := parsePages(text); got != want {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
}

func TestIsDisk(t *testing.T) {
	for name, want := range map[string]bool{
		"sda": true, "nvme0n1": true, "vda": true, "mmcblk0": true,
		"loop0": false, "ram0": false, "zram0": false, "dm-0": false, "md0": false, "sr0": false,
	} {
		if isDisk(name) != want {
			t.Errorf("isDisk(%q) is %v", name, !want)
		}
	}
}

func TestDisks(t *testing.T) {
	whole := map[string]bool{"sda": true, "nvme0n1": true}
	before := parseDiskstats(
		"   7       0 loop0 10 0 20 5 0 0 0 0 0 5 5\n"+
			"   8       0 sda 1000 10 8000 500 2000 20 16000 1500 0 900 2000 0 0 0 0 0 0\n"+
			"   8       1 sda1 900 10 7000 400 1900 20 15000 1400 0 800 1800\n"+
			" 259       0 nvme0n1 5000 0 40000 1000 5000 0 40000 1000 0 700 2000\n"+
			" 259       1 nvme0n1p1 4000 0 30000 900 4000 0 30000 900 0 600 1800\n", whole)
	after := parseDiskstats(
		"   8       0 sda 1010 10 8080 700 2030 20 16240 2300 0 1800 3000\n"+
			"   8       1 sda1 990 10 7900 9000 1990 20 15900 9000 0 9999 18000\n"+
			" 259       0 nvme0n1 6000 0 48000 1100 5000 0 40000 1000 0 800 2100\n", whole)
	if len(before) != 2 {
		t.Fatalf("partitions or loop devices were counted: %+v", before)
	}
	disk, busy, delay := busiestDisk(before, after, 1)
	if disk != "sda" || busy != 0.9 || delay != 25*time.Millisecond {
		t.Errorf("got %v %v, want 0.9 25ms", busy, delay)
	}
	if read, written, size := traffic(before, after, "sda", 1); read != 80*512 || written != 240*512 || size != 8*512 {
		t.Errorf("traffic: got %v, %v and %v", read, written, size)
	}
	if read, written, _ := traffic(nil, after, "sda", 1); read != -1 || written != -1 {
		t.Errorf("traffic without an earlier reading: got %v and %v", read, written)
	}
	if _, busy, delay = busiestDisk(nil, after, 1); busy != -1 || delay != -1 {
		t.Errorf("without an earlier reading: got %v %v", busy, delay)
	}
}

func TestParseSwaps(t *testing.T) {
	const head = "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n"
	for text, want := range map[string]bool{
		"":   false,
		head: false,
		head + "/dev/zram0                              partition\t8388604\t\t1024\t\t100\n": true,
		head + "/dev/zram0                              partition\t8388604\t\t0\t\t100\n":    false,
		head + "/swapfile                               file\t\t2097148\t\t512\t\t-2\n":      false,
		head + "/dev/zram0 partition 8388604 1024 100\n/dev/sda2 partition 8388604 77 -2\n":  false,
	} {
		if got := parseSwaps(text); got != want {
			t.Errorf("%q: got %v", text, got)
		}
	}
}

func TestParseStall(t *testing.T) {
	for text, want := range map[string]int64{
		"some avg10=1.00 avg60=0.50 avg300=0.10 total=123456\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=99\n": 123456,
		"full avg10=0.00 avg60=0.00 avg300=0.00 total=99\n":                                                      -1,
		"some avg10=0.00 total=much\n":                                                                           -1,
		"":                                                                                                       -1,
	} {
		if got := parseStall(text); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}

func TestParseProcess(t *testing.T) {
	const rest = " S 1 100 100 0 -1 4194560 500 0 2 0 150 50 7 3 20 0 4 0 8888 1000000 250 18446744073709551615\n"
	for _, c := range []struct{ text, name string }{
		{"100 (bash)" + rest, "bash"},
		{"100 (Isolated Web Co)" + rest, "Isolated Web Co"},
		{"100 (tmux: server)" + rest, "tmux: server"},
		{"100 ((sd-pam))" + rest, "(sd-pam)"},
		{"100 (a) R 2 (b)" + rest, "a) R 2 (b"},
		{"100 (evil\x1b[2J\nx)" + rest, "evil\x1b[2J\nx"}, // display makes it harmless
		{"100 (cut\xc3)" + rest, "cut\xc3"},
	} {
		got, ok := parseProcess(100, c.text)
		if want := (processStat{name: c.name, parent: 1, threads: 4, ticks: 200, started: 8888}); !ok || got != want {
			t.Errorf("%q: got %+v %v, want %+v", c.text, got, ok, want)
		}
	}
	for _, text := range []string{"", "100 (bash) S 1", "100 bash S 1"} {
		if _, ok := parseProcess(100, text); ok {
			t.Errorf("%q was accepted", text)
		}
	}
	for _, c := range []struct {
		pid  int
		text string
	}{
		{2, "2 (kthreadd) S 0" + rest[4:]},
		{90, "90 (kworker/0:1-events) I 2" + rest[4:]},
	} {
		if p, ok := parseProcess(c.pid, c.text); !ok || !p.kernel {
			t.Errorf("%q is a kernel thread: %+v", c.text, p)
		}
	}
}

func TestParseStatmAndIO(t *testing.T) {
	if got := parseStatm("5000 3000 1000 10 0 800 0\n", 4096); got != 2000*4096 {
		t.Errorf("memory: got %d", got)
	}
	if got := parseStatm("", 4096); got != 0 {
		t.Errorf("empty statm: got %d", got)
	}
	text := "rchar: 9999\nwchar: 8888\nsyscr: 10\nsyscw: 10\nread_bytes: 4096\nwrite_bytes: 8192\ncancelled_write_bytes: 100\n"
	if read, written := parseIO(text); read != 4096 || written != 8192 {
		t.Errorf("traffic: got %d and %d", read, written)
	}
}

func TestRelativeSpeed(t *testing.T) {
	for _, c := range []struct {
		current, base string
		want          float64
	}{
		{"1500000\n", "3000000\n", 0.5},
		{"1500000\n", "", -1}, // unknown is better than a guess
		{"", "3000000\n", -1},
	} {
		if got := relativeSpeed(c.current, c.base); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestFindsItself(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	block := make([]byte, 300<<20)
	for i := 0; i < len(block); i += 4096 {
		block[i] = 1
	}
	for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); {
	}
	s, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Base(os.Args[0])
	me := display(file[:min(15, len(file))]) // Linux keeps 15 bytes of a name
	for _, p := range s.Programs {
		if p.Name == me {
			if p.CPU < 0.5 || p.CPU > 2.5 || p.Memory < 300<<20 || p.Memory > 900<<20 {
				t.Fatalf("one busy core and 300 MB were measured as %+v", p)
			}
			if s.CPU <= 0 || s.MemTotal == 0 || s.MemFree >= s.MemTotal || s.Commit <= 0 {
				t.Fatalf("implausible: %+v", s)
			}
			_ = block[len(block)-1]
			return
		}
	}
	t.Fatalf("%s is not among the programs: %+v", me, s.Programs)
}

func TestFetch(t *testing.T) {
	// On processors without the few lines that empty the cache it is 0.
	if got := newPath().fetch(); got != 0 && (got < 30 || got > 5000) {
		t.Errorf("a fetch took %v ns", got)
	}
}

func TestTheCacheOfZFS(t *testing.T) {
	const stats = "13 1 0x01 123 33456 5270632130 14131421231\nname                            type data\nhits                            4    91283\nc_min                           4    2147483648\nsize                            4    60129542144\n"
	if got := parseARC(stats); got != 60129542144-2147483648 {
		t.Error(got)
	}
	if got := parseARC("size 4 5\nc_min 4 9\n"); got != 0 {
		t.Error(got)
	}
}

func TestSharedMemoryCountsOnce(t *testing.T) {
	const status = "Name:\tpostgres\nVmRSS:\t 4500000 kB\nRssAnon:\t 20000 kB\nRssFile:\t 9000 kB\nRssShmem:\t 4194304 kB\n"
	if got := parseShared(status); got != 4<<30 {
		t.Error(got)
	}
	if got := parseShmem("MemTotal: 5 kB\nShmem:  2048 kB\n"); got != 2<<20 {
		t.Error(got)
	}
	if parseKilled("pgfault 5\noom_kill 3\n") != 3 || parseKilled("pgfault 5\n") != -1 {
		t.Error("programs that were ended")
	}
	all := merge([]process{{id: 1, name: "postgres", memory: 20 << 20, shared: 4 << 30}, {id: 2, name: "postgres", memory: 30 << 20, shared: 3 << 30}, {id: 3, name: "bash", memory: 5 << 20}}, 6)
	for _, p := range all {
		if p.Name == "postgres" && p.Memory != 4<<30+50<<20 {
			t.Errorf("%+v", p)
		}
	}
}
