// Command raw prints the measurements that lagbox works with, to choose limits and
// to compare them with other tools.
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

var parts bool

func main() {
	seconds := flag.Int("seconds", 3, "how many readings, one per second")
	mean := flag.Bool("mean", false, "print one line with the means instead of every reading")
	flag.BoolVar(&parts, "parts", false, "print what took longer than 0.3 seconds, on Windows; nothing else")
	flag.Parse()
	if parts {
		sample.StayInMemory()
		watchParts()
	}
	r, err := sample.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Close()
	time.Sleep(sample.WarmUp)
	r.Read()
	var all []sample.Snapshot
	for range *seconds {
		time.Sleep(time.Second)
		s, err := r.Read()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if parts {
			continue
		}
		if all = append(all, s); !*mean {
			show([]sample.Snapshot{s})
			sort.Slice(s.Programs, func(i, j int) bool { return s.Programs[i].Peak > s.Programs[j].Peak })
			for _, p := range s.Programs[:min(3, len(s.Programs))] {
				fmt.Printf("   %-16s cpu %.2f peak %.2f full %d memory %d MB read %.1f write %.1f MB/s gpu %.2f %s\n", p.Name, p.CPU, p.Peak, p.Full, p.Memory>>20, p.Read/1e6, p.Write/1e6, p.GPU, p.By)
			}
		}
	}
	if *mean && !parts {
		show(all)
	}
}

func show(s []sample.Snapshot) {
	mean := func(of func(sample.Snapshot) float64) float64 {
		sum := 0.0
		for _, x := range s {
			sum += of(x)
		}
		return sum / float64(len(s))
	}
	last := s[len(s)-1]
	var worst time.Duration
	for _, x := range s {
		worst = max(worst, x.Worst)
	}
	fmt.Printf("cpu %.2f  late %.2f ms, worst %.1f  free %.0f %%  commit %.2f  pages in %.0f out %.0f  disk %.2f, %.1f ms, read %.1f write %.1f MB/s  gpu %.2f  speed %.2f",
		mean(func(x sample.Snapshot) float64 { return x.CPU }), mean(func(x sample.Snapshot) float64 { return float64(x.Late) / 1e6 }), float64(worst)/1e6,
		100*mean(func(x sample.Snapshot) float64 { return float64(x.MemFree) / float64(x.MemTotal) }), last.Commit, mean(func(x sample.Snapshot) float64 { return x.PageIns }), mean(func(x sample.Snapshot) float64 { return x.PageOuts }),
		mean(func(x sample.Snapshot) float64 { return x.DiskBusy }), mean(func(x sample.Snapshot) float64 { return float64(x.DiskDelay) / 1e6 }), mean(func(x sample.Snapshot) float64 { return x.DiskRead })/1e6, mean(func(x sample.Snapshot) float64 { return x.DiskWrite })/1e6, last.GPU, last.Speed)
	slower, n := 0.0, 0
	for _, x := range s {
		if x.Slower > 0 {
			slower += x.Slower
			n++
		}
	}
	if n > 0 {
		fmt.Printf("  slower %.2f", slower/float64(n))
	}
	if last.Pressure != nil {
		fmt.Printf("  waiting: cpu %.2f memory %.2f disk %.2f",
			mean(func(x sample.Snapshot) float64 { return x.Pressure.CPU }), mean(func(x sample.Snapshot) float64 { return x.Pressure.Memory }), mean(func(x sample.Snapshot) float64 { return x.Pressure.Disk }))
	}
	fmt.Printf("  fetch %.0f ns", mean(func(x sample.Snapshot) float64 { return x.Fetch }))
	fmt.Printf("  sent %.0f/s, again %.1f %%", mean(func(x sample.Snapshot) float64 { return x.Sent }), 100*mean(func(x sample.Snapshot) float64 { return x.Resent }))
	if len(last.Hung) > 0 {
		fmt.Printf("  hung %v", last.Hung)
	}
	fmt.Println()
}
