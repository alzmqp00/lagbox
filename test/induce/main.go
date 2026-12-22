// Command induce makes a computer slow on purpose, for a limited time, so that
// lagbox can be tested against causes that are known.
//
//	induce -cause cpu|onecore|disk|memory -seconds 10
package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// more holds the causes that only one operating system has.
var more = map[string]func(end time.Time){}

func main() {
	cause := flag.String("cause", "", "cpu, brief, onecore, traffic, disk, files, memory, pipe, cache, and on Windows hang, freeze or promise; heat on Intel and AMD")
	seconds := flag.Int("seconds", 10, "stop after this time, at most 60")
	threads := flag.Int("threads", 0, "how many to use, for cpu and disk")
	megabytes := flag.Int("megabytes", 1024, "how much memory to take, or the size of the test file")
	block := flag.Int("block", 4, "size of one write in KB, for disk")
	flag.Parse()
	end := time.Now().Add(time.Duration(min(*seconds, 60)) * time.Second)
	switch *cause {
	case "cpu":
		n := *threads
		if n == 0 {
			n = runtime.NumCPU()
		}
		runtime.GOMAXPROCS(n) // more threads than cores are possible
		spin(n, end)
	case "brief":
		brief(end)
	case "moment":
		runtime.GOMAXPROCS(1)
		spin(1, time.Now().Add(150*time.Millisecond))
	case "files":
		if err := files(end); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	case "onecore":
		runtime.GOMAXPROCS(1)
		spin(1, end)
	case "disk":
		// One writer cannot slow down a modern SSD. Many at once make a queue.
		n := *threads
		if n == 0 {
			n = 64
		}
		var wait sync.WaitGroup
		for range n {
			wait.Go(func() {
				if err := churn(max(*megabytes/n, 1), *block, end); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			})
		}
		wait.Wait()
	case "traffic":
		n := *threads
		if n == 0 {
			n = runtime.NumCPU() / 2
		}
		traffic(n, end)
	case "pipe":
		pipe(end)
	case "cache":
		if err := reread(end); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	case "memory":
		hold(*megabytes, end)
	default:
		if run := more[*cause]; run != nil {
			run(end)
			return
		}
		flag.Usage()
		os.Exit(2)
	}
}

func spin(threads int, end time.Time) {
	var wait sync.WaitGroup
	for range threads {
		wait.Go(func() {
			for x := uint64(1); time.Now().Before(end); {
				for range 1 << 20 {
					x = x*6364136223846793005 + 1
				}
				if x == 0 { // never true; it keeps the compiler from removing the loop
					return
				}
			}
		})
	}
	wait.Wait()
}

// brief starts a program that works for a moment, again and again, on every core. That is
// what compiling or installing something looks like: nobody is there long enough to be seen.
func brief(end time.Time) {
	var wait sync.WaitGroup
	for range runtime.NumCPU() {
		wait.Go(func() {
			for time.Now().Before(end) {
				if err := exec.Command(os.Args[0], "-cause", "moment").Run(); err != nil {
					fmt.Fprintln(os.Stderr, err)
					return
				}
			}
		})
	}
	wait.Wait()
}

// files writes small new files and reads them, which gives an antivirus a lot to do.
func files(end time.Time) error {
	dir, err := os.MkdirTemp("", "lagbox-induce-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var wait sync.WaitGroup
	for thread := range 4 {
		wait.Go(func() {
			content := make([]byte, 6000)
			for i := 0; time.Now().Before(end); i++ {
				rand.Read(content)
				name := filepath.Join(dir, fmt.Sprintf("%d-%d.txt", thread, i%64))
				if os.WriteFile(name, content, 0o600) != nil {
					return
				}
				os.ReadFile(name)
			}
		})
	}
	wait.Wait()
	return nil
}

// traffic moves data around in memory, more than fits into any cache. The processor
// is only half busy, but the way to the memory is full.
func traffic(threads int, end time.Time) {
	var wait sync.WaitGroup
	for range threads {
		wait.Go(func() {
			from, to := make([]byte, 16<<20), make([]byte, 16<<20)
			for time.Now().Before(end) {
				copy(to, from)
			}
		})
	}
	wait.Wait()
}

// churn writes small blocks all over a file and forces each one onto the disk.
func churn(megabytes, kilobytes int, end time.Time) error {
	f, err := os.CreateTemp("", "lagbox-induce-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	block := make([]byte, kilobytes<<10)
	rand.Read(block)
	places := max(int64(megabytes)<<10/int64(kilobytes), 1)
	for i := int64(0); time.Now().Before(end); i++ {
		if _, err := f.WriteAt(block, i*7919%places*int64(len(block))); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
	}
	return nil
}

// pipe moves a lot of data from one part of the program to the other. The disk has
// nothing to do with it, but Windows counts it like reading and writing a file.
func pipe(end time.Time) {
	r, w, err := os.Pipe()
	if err != nil {
		return
	}
	go func() {
		b := make([]byte, 1<<20)
		for time.Now().Before(end) {
			w.Write(b)
		}
		w.Close()
	}()
	b := make([]byte, 1<<20)
	for {
		if _, err := r.Read(b); err != nil {
			return
		}
	}
}

// reread reads a small file again and again. It comes from the cache in memory.
func reread(end time.Time) error {
	f, err := os.CreateTemp("", "lagbox-induce-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	b := make([]byte, 1<<20)
	for range 32 {
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	for i := int64(0); time.Now().Before(end); i++ {
		if _, err := f.ReadAt(b, i%32<<20); err != nil {
			return err
		}
	}
	return nil
}

// take gets memory from the system. Go ends a program that gets none, which is no help here,
// so Windows has its own way.
var take = func(size int) []byte { return make([]byte, size) }

// hold takes memory and keeps touching it, so that it cannot be moved away quietly.
func hold(megabytes int, end time.Time) {
	blocks := make([][]byte, 0, megabytes)
	for len(blocks) < megabytes && time.Now().Before(end) {
		b := take(1 << 20)
		if b == nil { // the system may need a moment to make room
			time.Sleep(50 * time.Millisecond)
			continue
		}
		rand.Read(b) // random data cannot be compressed
		blocks = append(blocks, b)
	}
	for time.Now().Before(end) {
		for _, b := range blocks {
			for j := 0; j < len(b); j += 4096 {
				b[j]++
			}
			if time.Now().After(end) {
				return
			}
		}
	}
}
