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
	"runtime"
	"sync"
	"time"
)

// more holds the causes that only one operating system has.
var more = map[string]func(end time.Time){}

func main() {
	cause := flag.String("cause", "", "cpu, onecore, disk, memory, and on Windows hang or freeze")
	seconds := flag.Int("seconds", 10, "stop after this time, at most 60")
	threads := flag.Int("threads", 0, "how many to use, for cpu and disk")
	megabytes := flag.Int("megabytes", 1024, "how much memory to take, or the size of the test file")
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
				if err := churn(max(*megabytes/n, 1), end); err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
			})
		}
		wait.Wait()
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

// churn writes small blocks all over a file and forces each one onto the disk.
func churn(megabytes int, end time.Time) error {
	f, err := os.CreateTemp("", "lagbox-induce-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	block := make([]byte, 1<<20)
	rand.Read(block)
	for i := int64(0); time.Now().Before(end); i++ {
		if _, err := f.WriteAt(block, (i*7919%int64(megabytes))<<20); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
	}
	return nil
}

// hold takes memory and keeps touching it, so that it cannot be moved away quietly.
func hold(megabytes int, end time.Time) {
	blocks := make([][]byte, 0, megabytes)
	for i := 0; i < megabytes && time.Now().Before(end); i++ {
		b := make([]byte, 1<<20)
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
