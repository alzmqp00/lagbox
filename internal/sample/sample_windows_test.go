package sample

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

func TestLayoutOfProcessInfo(t *testing.T) {
	// The offsets are fixed by Windows; a wrong one would silently blame the wrong program.
	var p processInfo
	for name, c := range map[string][2]uintptr{
		"created": {unsafe.Offsetof(p.created), 32}, "user": {unsafe.Offsetof(p.user), 40}, "nameLength": {unsafe.Offsetof(p.nameLength), 56},
		"name": {unsafe.Offsetof(p.name), 64}, "id": {unsafe.Offsetof(p.id), 80}, "private": {unsafe.Offsetof(p.private), 200},
		"bytesRead": {unsafe.Offsetof(p.bytesRead), 232}, "size": {unsafe.Sizeof(p), 256},
	} {
		if c[0] != c[1] {
			t.Errorf("%s is at %d, want %d", name, c[0], c[1])
		}
	}
}

func TestThreadsAreMeasuredOneByOne(t *testing.T) {
	var x threadInfo
	if unsafe.Sizeof(x) != 80 || unsafe.Offsetof(x.id) != 48 {
		t.Fatalf("size %d, id at %d", unsafe.Sizeof(x), unsafe.Offsetof(x.id))
	}
	done := make(chan struct{})
	defer close(done)
	for range 3 {
		go func() {
			runtime.LockOSThread()
			for {
				select {
				case <-done:
					return
				default:
				}
			}
		}()
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	time.Sleep(1500 * time.Millisecond)
	s, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Programs {
		if p.Name == display(filepath.Base(os.Args[0])) {
			roomy := runtime.NumCPU() >= 4 // with fewer cores the three have to share them
			if p.CPU < 1 || p.Peak < 0.3 || p.Peak > 1.1 || p.Full > 3 || roomy && p.Full < 2 {
				t.Errorf("three busy threads were measured as %+v", p)
			}
			return
		}
	}
	t.Errorf("not among %+v", s.Programs)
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
	me := display(filepath.Base(os.Args[0]))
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

func BenchmarkRead(b *testing.B) {
	r, err := New()
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()
	w := r.(*windowsReader)
	loaded := <-w.beside.loading // wait for the counters, and put them back
	w.beside.loading <- loaded
	b.Run("everything", func(b *testing.B) {
		for b.Loop() {
			r.Read()
		}
	})
	b.Run("processes", func(b *testing.B) {
		for b.Loop() {
			w.processes()
		}
	})
	b.Run("counters", func(b *testing.B) {
		for b.Loop() {
			w.beside.counters.collect()
		}
	})
}

// Windows has a simple function for the same question. It knows only one group of
// processors, which is all of them on a computer with 64 or fewer.
func TestLoadOfAllProcessors(t *testing.T) {
	if n, _, _ := groupCount.Call(); n != 1 {
		t.Skip("this computer has more than one group of processors")
	}
	ask := func() (idle, total int64) {
		var kernel, user int64
		kernel32.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
		return idle, kernel + user
	}
	r := &windowsReader{}
	r.busy()
	idle, total := ask()
	time.Sleep(700 * time.Millisecond)
	got := r.busy()
	idle2, total2 := ask()
	want := 1 - float64(idle2-idle)/float64(total2-total)
	if r.cores != runtime.NumCPU() || got < want-0.05 || got > want+0.05 {
		t.Errorf("%d processors, %.3f busy; Windows says %d and %.3f", r.cores, got, runtime.NumCPU(), want)
	}
}
