package sample

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestLayoutOfDiskAndPageCounters(t *testing.T) {
	var d diskCounters
	var p pageCounters
	for name, c := range map[string][2]uintptr{
		"idle": {unsafe.Offsetof(d.idle), 32}, "reads": {unsafe.Offsetof(d.reads), 40}, "at": {unsafe.Offsetof(d.at), 56}, "disk": {unsafe.Sizeof(d), 88},
		"pagesRead": {unsafe.Offsetof(p.pagesRead), 80}, "page reads": {unsafe.Offsetof(p.reads), 84}, "pagesOut": {unsafe.Offsetof(p.pagesOut), 96},
	} {
		if c[0] != c[1] {
			t.Errorf("%s: %d, want %d", name, c[0], c[1])
		}
	}
}

func TestSeesWhatItWrites(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	f, err := os.Create(filepath.Join(t.TempDir(), "x"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	const size = 40 << 20
	start := time.Now()
	f.Write(make([]byte, size))
	f.Sync()
	s, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	seconds := time.Since(start).Seconds()
	if s.DiskWrite*seconds < 0.7*size || s.DiskBusy <= 0 || s.DiskDelay <= 0 {
		t.Errorf("wrote %d MB in %.2f s, but the disk says %+v", size>>20, seconds, s)
	}
}

func TestComparingDisks(t *testing.T) {
	const second = 10_000_000
	before := map[int]diskCounters{
		0: {read: 1e6, written: 2e6, idle: 5 * second, reads: math.MaxUint32, at: 9 * second},
		1: {at: 9 * second, idle: 5 * second},
	}
	after := map[int]diskCounters{
		0: {read: 3e6, written: 2e6, readTime: second / 2, idle: 5*second + second/10*2, reads: 49, at: 10 * second}, // the number of reads has started again
		1: {written: 7e6, at: 10 * second, idle: 6 * second},
		2: {read: 9e9, at: 10 * second}, // was not there before
	}
	var s Snapshot
	compareDisks(before, after, &s)
	if math.Abs(s.DiskBusy-0.8) > 1e-9 || s.DiskDelay != 10*time.Millisecond || s.DiskRead != 2e6 || s.DiskWrite != 0 {
		t.Errorf("%+v", s)
	}
	compareDisks(nil, after, &s)
	if s.DiskBusy != -1 || s.DiskDelay != -1 || s.DiskRead != -1 || s.DiskWrite != -1 {
		t.Errorf("without an earlier answer: %+v", s)
	}
}

// A backup keeps a slow USB disk busy, while the pages come from the fast one.
func TestPagesComeFromOneDisk(t *testing.T) {
	before := map[int]diskCounters{0: {}, 1: {}}
	after := map[int]diskCounters{0: {reads: 10, readTime: 10 * 1000}, 1: {reads: 100, readTime: 100 * 800_000}} // 0.1 ms and 80 ms each
	if got := readDelay(before, after, map[int]bool{0: true}); got != 100*time.Microsecond {
		t.Error(got)
	}
	if got := readDelay(before, after, nil); got < 70*time.Millisecond {
		t.Error(got)
	}
	if got := readDelay(before, before, nil); got != 0 {
		t.Error(got)
	}
}

func TestLettersOfTheDisks(t *testing.T) {
	d := findDrives()
	n, ok := diskOf(os.Getenv("SystemDrive"))
	t.Logf("%+v, page files %q", d, pageFileNames())
	if !ok || !strings.Contains(d.names[n], os.Getenv("SystemDrive")) || !d.pages[n] {
		t.Errorf("the disk of the system is %d %v: %+v", n, ok, d)
	}
}
