package sample

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

func burn(threads int, long time.Duration) {
	var wait sync.WaitGroup
	for range threads {
		wait.Go(func() {
			for end := time.Now().Add(long); time.Now().Before(end); {
			}
		})
	}
	wait.Wait()
}

// These need a real Mac. They compare what its libraries say with something that is known.
func TestWhatTheLibrariesSay(t *testing.T) {
	h := askHost()
	first, ok := h.load()
	if !ok {
		t.Fatal("macOS does not tell how busy the processor is")
	}
	burn(runtime.NumCPU(), 1500*time.Millisecond)
	second, _ := h.load()
	if got := second.since(first); got < 0.8 || got > 1 {
		t.Errorf("every core was busy, and that shows as %v: %v, then %v", got, first, second)
	}
	pages, ok := h.memory()
	t.Logf("pages since the start: %+v %v", pages, ok)

	before := h.disks()
	f, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 1<<20)
	for i := range block {
		block[i] = byte(i * i >> 3)
	}
	start := time.Now()
	for range 200 {
		f.Write(block)
	}
	f.Sync()
	took := time.Since(start)
	f.Close()
	after := h.disks()
	t.Logf("disks before %+v\nand after 200 MB in %v %+v", before, took, after)
	written := uint64(0)
	for id, d := range after {
		written += d.written - before[id].written
	}
	if written < 150<<20 || written > 2000<<20 {
		t.Errorf("200 MB were written, and it says %d MB", written>>20)
	}
	t.Logf("graphics %v, heat %v", h.graphics(), h.heat())
	for name, ask := range map[string]func(){"load": func() { h.load() }, "memory": func() { h.memory() }, "disks": func() { h.disks() }, "graphics": func() { h.graphics() }, "heat": func() { h.heat() }} {
		start := time.Now()
		for range 20 {
			ask()
		}
		t.Logf("%s takes %v", name, time.Since(start)/20)
	}
}

// How late are timers when nothing is going on, and when every core is busy?
func TestTimersOfThisMac(t *testing.T) {
	naps := func(n int) (median, worst time.Duration) {
		var all []time.Duration
		for range n {
			start := clock()
			<-time.After(nap)
			all = append(all, clock()-start-nap)
		}
		slices.Sort(all)
		return all[n/2], all[n-1]
	}
	a, b := naps(30)
	t.Logf("at rest: half of the naps were over %v late, the worst %v", a, b)
	go burn(2*runtime.NumCPU(), 4*time.Second)
	time.Sleep(200 * time.Millisecond)
	a, b = naps(30)
	t.Logf("with two threads for every core: %v, the worst %v", a, b)
}
