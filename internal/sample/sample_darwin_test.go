package sample

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This runs only on a real Mac. It checks what cannot be checked elsewhere: the
// system calls, the layouts and the unit of the processor time.
func TestReadThisMac(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for start := time.Now(); time.Since(start) < time.Second; { // keep one core busy
	}
	s, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", s)
	if s.CPU < 0.9/float64(s.Cores) || s.CPU > 1 {
		t.Errorf("one of %d cores was busy, and that shows as %v", s.Cores, s.CPU)
	}
	if s.DiskBusy < 0 || s.DiskBusy > 1 || s.DiskRead < 0 || s.DiskWrite < 0 || s.PageIns < 0 || s.PageOuts < 0 {
		t.Errorf("disk %v %v %v, pages %v %v", s.DiskBusy, s.DiskRead, s.DiskWrite, s.PageIns, s.PageOuts)
	}
	if s.SystemSize < 1<<30 || s.SystemFree == 0 || s.SystemFree > s.SystemSize {
		t.Errorf("%d free of %d on the disk", s.SystemFree, s.SystemSize)
	}
	if s.MemTotal < 1<<30 || s.MemFree == 0 || s.MemFree > s.MemTotal {
		t.Errorf("memory: %d free of %d", s.MemFree, s.MemTotal)
	}
	if s.Commit > 1 { // -1 on a Mac that has no swap yet
		t.Errorf("commit: %v", s.Commit)
	}
	if s.Alarm != 1 && s.Alarm != 2 && s.Alarm != 4 {
		t.Errorf("memory pressure: %d", s.Alarm)
	}
	self := filepath.Base(os.Args[0])
	for _, p := range s.Programs {
		if p.Name != self {
			continue
		}
		if translated, _ := sysctlNumber("sysctl.proc_translated", 4); translated != 1 && (p.CPU < 0.3 || p.CPU > 2) {
			t.Errorf("one busy core shows as %v cores", p.CPU)
		}
		if p.Memory < 1<<20 || p.Memory > 1<<30 {
			t.Errorf("memory of this test: %d", p.Memory)
		}
		return
	}
	t.Errorf("%s is not among %+v", self, s.Programs)
}
