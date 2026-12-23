package sample

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredit(t *testing.T) {
	// Compilers work eight at a time, each for a moment. Between two readings all of them
	// have changed, and many others have come and gone. An editor was there all the time,
	// and a game that used two cores has been closed.
	before := []process{{id: 1, name: "editor", cpu: 0.5}, {id: 2, name: "game", cpu: 2}, {id: 3, name: "clock"}}
	now := []process{{id: 1, name: "editor", cpu: 0.5}}
	for i := range uint64(8) {
		before = append(before, process{id: 10 + i, born: 1, name: "compiler", cpu: 0.05, pace: 0.5})
		now = append(now, process{id: 10 + i, born: 2, name: "compiler", cpu: 0.05, pace: 0.5}) // the same numbers, used again
	}
	sums := map[string]float64{}
	running := 0
	for _, p := range credit(before, now, 6) {
		sums[p.name] += p.cpu
		if !p.ended {
			running++
		}
	}
	if sums["editor"] != 0.5 || math.Abs(sums["compiler"]-5.2) > 0.02 || math.Abs(sums["game"]-1.2) > 0.02 || sums["clock"] > 0.02 || running != 9 {
		t.Errorf("%d are running, and they used %v", running, sums)
	}
	for _, missing := range []float64{0, -1} {
		if got := credit(before, now, missing); len(got) != len(now) {
			t.Errorf("%v cores were missing, and somebody got them", missing)
		}
	}
	if got := credit(now, now[:1], 1); len(got) != 9 || len(now) != 9 || now[1].name != "compiler" {
		t.Error("the list of the last reading was changed")
	}
	if got := credit(nil, []process{{name: "editor"}}, 1); len(got) != 1 {
		t.Error("nobody came or went, but somebody was blamed")
	}
	if pace(0.5, 0.5, 1) != 1 || pace(0.3, 0.1, 2) != 2 || pace(0.001, 0, 1) != 0.064 || pace(0, 1, 1) != leastPace {
		t.Error("the pace is wrong")
	}
}

func TestStarters(t *testing.T) {
	all := []process{
		{id: 1, born: 1, name: "Windows services"},
		{id: 2, parent: 1, born: 2, name: "File Explorer"},
		{id: 3, parent: 2, born: 3, name: "VS Code"},
		{id: 4, parent: 3, born: 4, name: "VS Code"},
		{id: 5, parent: 4, born: 5, name: "PowerShell"},
		{id: 6, parent: 5, born: 6, name: "Node.js"},
		{id: 7, parent: 2, born: 7, name: "WindowsTerminal"},
		{id: 8, parent: 7, born: 8, name: "bash"},
		{id: 9, parent: 8, born: 9, name: "make"},
		{id: 10, parent: 9, born: 10, name: "GCC"},
		{id: 11, parent: 6, born: 5, name: "older than its parent"},
		{id: 12, parent: 13, born: 12, name: "circle"},
		{id: 13, parent: 12, born: 12, name: "circle"},
		{id: 14, parent: 99, born: 14, name: "orphan"},
		{id: 15, parent: 6, born: 15, name: "Node.js"},
	}
	want := []string{"", "", "", "", "VS Code", "VS Code", "", "", "", "make", "", "", "", "", "VS Code"}
	for i, got := range starters(all) {
		if got != want[i] {
			t.Errorf("%s (%d) was started by %q, want %q", all[i].name, all[i].id, got, want[i])
		}
	}
}

func TestOnlyTheMainStarterIsNamed(t *testing.T) {
	all := []process{
		{id: 1, born: 1, name: "Teams"},
		{id: 2, born: 1, name: "Widgets"},
		{id: 3, parent: 1, born: 2, name: "Edge WebView", cpu: 3, memory: 300},
		{id: 4, parent: 2, born: 2, name: "Edge WebView", cpu: 0.1, memory: 100},
	}
	by := func() string {
		for _, p := range merge(all, 6) {
			if p.Name == "Edge WebView" {
				return p.By
			}
		}
		return "?"
	}
	if got := by(); got != "Teams" {
		t.Errorf("got %q", got)
	}
	all[3].cpu, all[3].memory = 2.9, 500
	if got := by(); got != "Widgets" && got != "" {
		t.Errorf("got %q", got)
	}
	all[2].cpu, all[2].memory, all[3].cpu, all[3].memory = 1, 100, 1, 100
	if got := by(); got != "" {
		t.Errorf("half and half, but it blames %q", got)
	}
}

// TestSeesProgramsThatLiveOnlyBriefly starts many programs one after the other, as a
// compiler does. Without credit, a reading every two seconds finds a tenth of their work.
func TestSeesProgramsThatLiveOnlyBriefly(t *testing.T) {
	const variable = "LAGBOX_TEST_WORK"
	if os.Getenv(variable) != "" {
		for end := time.Now().Add(200 * time.Millisecond); time.Now().Before(end); {
		}
		os.Exit(0)
	}
	const atOnce = 2
	if runtime.NumCPU() < 2*atOnce {
		t.Skip("too few cores for a clear answer")
	}
	stop := make(chan struct{})
	var used atomic.Int64 // what the programs that have ended really used
	var workers sync.WaitGroup
	defer workers.Wait()
	defer close(stop)
	for range atOnce {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				c := exec.Command(os.Args[0], "-test.run", "TestSeesProgramsThatLiveOnlyBriefly")
				c.Env = append(os.Environ(), variable+"=1")
				if c.Run() != nil {
					return
				}
				used.Add(int64(c.ProcessState.UserTime() + c.ProcessState.SystemTime()))
			}
		}()
	}
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	name, sum, n := display(filepath.Base(os.Args[0])), 0.0, 0
	began, before := time.Now(), used.Load()
	for range 3 {
		time.Sleep(2 * time.Second)
		s, err := r.Read()
		if err != nil {
			t.Fatal(err)
		}
		n++
		for _, p := range s.Programs {
			if strings.HasPrefix(name, p.Name) { // Linux cuts names after 15 characters
				sum += p.CPU
			}
		}
	}
	// Other tests may run at the same time, so the programs do not always get two cores. What counts
	// is how much they really got.
	truth := time.Duration(used.Load()-before).Seconds() / time.Since(began).Seconds()
	if truth < 0.5 {
		t.Skipf("this computer is too busy: %d programs at a time got only %.2f cores", atOnce, truth)
	}
	most := 1.4 * truth
	if System == "macOS" { // it does not say what its own programs have used, and some of that is taken for theirs
		most += 0.8
	}
	if mean := sum / float64(n); mean < 0.4*truth || mean > most {
		t.Errorf("programs that used %.2f cores were measured as %.2f", truth, mean)
	}
}
