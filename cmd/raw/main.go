// Command raw prints the measurements that lagbox works with.
package main

import (
	"fmt"
	"os"
	"sort"
	"time"

	"lagbox/internal/sample"
)

func main() {
	r, err := sample.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Close()
	for range 3 {
		time.Sleep(time.Second)
		s, err := r.Read()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("cpu %.2f speed %.2f free %d MB commit %.2f pages %.0f disk %.2f delay %.2f ms late %.2f ms gpu %.2f worst %.1f ms hung %v\n", s.CPU, s.Speed, s.MemFree>>20, s.Commit, s.PageIns, s.DiskBusy, float64(s.DiskDelay)/1e6, float64(s.Late)/1e6, s.GPU, float64(s.Worst)/1e6, s.Hung)
		sort.Slice(s.Programs, func(i, j int) bool { return s.Programs[i].Peak > s.Programs[j].Peak })
		for _, p := range s.Programs[:min(3, len(s.Programs))] {
			fmt.Printf("   %-16s cpu %.2f peak %.2f io %.1f MB/s gpu %.2f\n", p.Name, p.CPU, p.Peak, p.IO/1e6, p.GPU)
		}
	}
}
