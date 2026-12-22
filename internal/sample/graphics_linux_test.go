package sample

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// link makes /proc/<pid>/fd/<fd> point at a file, which need not exist.
func link(t testing.TB, root string, pid, fd int, to string) {
	t.Helper()
	dir := filepath.Join(root, "proc", strconv.Itoa(pid), "fd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, filepath.Join(dir, strconv.Itoa(fd))); err != nil {
		t.Fatal(err)
	}
}

func info(pid, fd int) string { return "proc/" + strconv.Itoa(pid) + "/fdinfo/" + strconv.Itoa(fd) }

func gpuShares(all []process) map[uint64]float64 {
	out := map[uint64]float64{}
	for _, p := range all {
		out[p.id] = math.Round(p.gpu*1000) / 1000
	}
	return out
}

const card0, card1 = "sys/class/drm/card0/device/", "sys/class/drm/card1/device/"

// amdCard is what a Radeon RX 7800 XT shows.
func amdCard(dir, busy, control, status string) map[string]string {
	const hwmon = "hwmon/hwmon3/"
	return map[string]string{
		dir + "uevent":               "DRIVER=amdgpu\nPCI_CLASS=30000\nPCI_ID=1002:747E\nPCI_SLOT_NAME=0000:03:00.0",
		dir + "gpu_busy_percent":     busy,
		dir + "mem_info_vram_total":  "17163091968",
		dir + "mem_info_vram_used":   "16642998272",
		dir + "mem_info_gtt_used":    "1610612736",
		dir + "power/control":        control,
		dir + "power/runtime_status": status,
		dir + hwmon + "name":         "amdgpu",
		dir + hwmon + "temp1_input":  "71000",
		dir + hwmon + "temp1_crit":   "100000",
		dir + hwmon + "temp1_label":  "edge",
		dir + hwmon + "temp2_input":  "104000",
		dir + hwmon + "temp2_crit":   "110000",
		dir + hwmon + "temp2_label":  "junction",
		dir + hwmon + "temp3_input":  "98000",
		dir + hwmon + "temp3_crit":   "100000",
		dir + hwmon + "temp3_label":  "mem",
		dir + hwmon + "freq2_label":  "mclk",
		dir + hwmon + "in0_label":    "vddgfx",
		dir + hwmon + "fan1_input":   "1450",
	}
}

// amdChip is the graphics inside a Ryzen, with 8 GB set aside by the firmware.
func amdChip(dir, busy string) map[string]string {
	const hwmon = "hwmon/hwmon5/"
	return map[string]string{
		dir + "uevent":              "DRIVER=amdgpu\nPCI_ID=1002:15BF\nPCI_SLOT_NAME=0000:c4:00.0",
		dir + "gpu_busy_percent":    busy,
		dir + "mem_info_vram_total": "8589934592",
		dir + "mem_info_vram_used":  "8500000000",
		dir + "mem_info_gtt_used":   "900000000",
		dir + "power/control":       "on",
		dir + hwmon + "name":        "amdgpu",
		dir + hwmon + "temp1_input": "52000",
		dir + hwmon + "temp1_label": "edge",
		dir + hwmon + "freq1_label": "sclk",
		dir + hwmon + "in0_label":   "vddgfx",
		dir + hwmon + "in1_label":   "vddnb",
	}
}

func TestDesktopWithAMDCard(t *testing.T) {
	root := t.TempDir()
	tree(t, root, amdCard(card1, "97", "on", "active"))
	tree(t, root, map[string]string{"sys/class/drm/card1-DP-1/status": "connected", "sys/class/drm/version": "drm 1.1.0"})
	g := newGraphics(root)
	busy, card := g.read(time.Unix(1000, 0), 0, nil)
	want := Card{Memory: 17163091968, Used: 16642998272, Spilled: 1610612736, Heat: 104, TooHot: 110}
	if busy != 0.97 || card == nil || *card != want {
		t.Fatalf("got %v %+v, want %+v", busy, card, want)
	}
}

func TestLaptopWithChipAndCard(t *testing.T) {
	root := t.TempDir()
	tree(t, root, amdCard(card0, "0", "auto", "active"))
	tree(t, root, amdChip(card1, "35"))
	g := newGraphics(root)
	at := time.Unix(1000, 0)
	busy, card := g.read(at, 0, nil)
	if busy != 0.35 || card == nil || card.Memory != 17163091968 || card.Heat == 0 {
		t.Fatalf("got %v %+v", busy, card)
	}
	// The idle card is left alone, so that it can fall asleep.
	tree(t, root, map[string]string{card0 + "gpu_busy_percent": "90"})
	if busy, card = g.read(at.Add(5*time.Second), 5, nil); busy != 0.35 || card.Heat != 0 {
		t.Fatalf("resting: got %v %+v", busy, card)
	}
	if busy, card = g.read(at.Add(20*time.Second), 5, nil); busy != 0.9 || card.Heat == 0 {
		t.Fatalf("asked again: got %v %+v", busy, card)
	}
	tree(t, root, map[string]string{card0 + "power/runtime_status": "suspended"})
	if busy, card = g.read(at.Add(25*time.Second), 5, nil); busy != 0.35 || card.Heat != 0 || card.Memory == 0 {
		t.Fatalf("asleep: got %v %+v", busy, card)
	}
}

func TestChipAloneHasNoCard(t *testing.T) {
	root := t.TempDir()
	tree(t, root, amdChip(card0, "99"))
	if busy, card := newGraphics(root).read(time.Unix(1000, 0), 0, nil); busy != 0.99 || card != nil {
		t.Fatalf("got %v %+v", busy, card)
	}
	// Without any sensor nobody can tell what it is.
	root = t.TempDir()
	files := amdChip(card0, "99")
	for name := range files {
		if filepath.Base(filepath.Dir(name)) == "hwmon5" {
			delete(files, name)
		}
	}
	tree(t, root, files)
	if _, card := newGraphics(root).read(time.Unix(1000, 0), 0, nil); card != nil {
		t.Fatalf("got %+v", card)
	}
}

func i915(client, render, video int) string {
	return "pos:\t0\nflags:\t02100002\nmnt_id:\t26\nino:\t1104\ndrm-driver:\ti915\ndrm-client-id:\t" + strconv.Itoa(client) +
		"\ndrm-pdev:\t0000:00:02.0\ndrm-total-system0:\t92 MiB\ndrm-engine-render:\t" + strconv.Itoa(render) +
		" ns\ndrm-engine-copy:\t0 ns\ndrm-engine-video:\t" + strconv.Itoa(video) +
		" ns\ndrm-engine-capacity-video:\t2\ndrm-engine-video-enhance:\t0 ns"
}

func TestLaptopWithIntel(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{card1 + "uevent": "DRIVER=i915\nPCI_SLOT_NAME=0000:00:02.0"})
	link(t, root, 100, 4, "/dev/dri/card1") // the desktop
	link(t, root, 100, 9, "/dev/dri/renderD128")
	link(t, root, 100, 10, "/home/x/notes")
	link(t, root, 200, 30, "/dev/dri/renderD128") // a browser
	link(t, root, 200, 31, "/dev/dri/renderD128") // the same opening, twice
	link(t, root, 300, 1, "/dev/null")
	write := func(render, video int) {
		tree(t, root, map[string]string{
			info(100, 4):  i915(1, render, 0),
			info(100, 9):  i915(2, render, 0),
			info(200, 30): i915(7, 0, video),
			info(200, 31): i915(7, 0, video),
		})
	}
	g := newGraphics(root)
	all := []process{{id: 100}, {id: 200}, {id: 300}}
	write(1e9, 1e9)
	at := time.Unix(1000, 0)
	if busy, card := g.read(at, 0, all); busy != -1 || card != nil {
		t.Fatalf("one reading is not enough: %v %+v", busy, card)
	}
	// In 5 s the desktop draws for 2 x 0.5 s, and the browser decodes for 6 s on two engines.
	write(1.5e9, 7e9)
	busy, card := g.read(at.Add(5*time.Second), 5, all)
	if got := gpuShares(all); busy != 0.6 || card != nil || got[200] != 0.6 || got[100] != 0 {
		t.Fatalf("got %v %+v %v", busy, card, got)
	}
	// A new program is only looked for now and then, and counters may go back a little.
	link(t, root, 300, 5, "/dev/dri/renderD128")
	tree(t, root, map[string]string{info(300, 5): i915(9, 4e9, 0)})
	write(1.4e9, 7e9)
	if busy, _ = g.read(at.Add(10*time.Second), 5, all); busy != 0 || len(g.holders) != 2 {
		t.Fatalf("got %v %v", busy, g.holders)
	}
	g.read(at.Add(30*time.Second), 20, all)
	tree(t, root, map[string]string{info(300, 5): i915(9, 8e9, 0)})
	busy, _ = g.read(at.Add(35*time.Second), 5, all)
	if got := gpuShares(all); busy != 0.8 || got[300] != 0.8 {
		t.Fatalf("got %v %v", busy, got)
	}
}

func TestTicksOfXe(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{card0 + "uevent": "DRIVER=xe\nPCI_SLOT_NAME=0000:00:02.0"})
	link(t, root, 100, 4, "/dev/dri/renderD128")
	write := func(rcs, total int) {
		tree(t, root, map[string]string{info(100, 4): "drm-driver:\txe\ndrm-client-id:\t3\ndrm-pdev:\t0000:00:02.0\n" +
			"drm-cycles-rcs:\t" + strconv.Itoa(rcs) + "\ndrm-total-cycles-rcs:\t" + strconv.Itoa(total) +
			"\ndrm-cycles-ccs:\t0\ndrm-total-cycles-ccs:\t" + strconv.Itoa(total) + "\ndrm-engine-capacity-ccs:\t4"})
	}
	g := newGraphics(root)
	all := []process{{id: 100}}
	write(1000, 100000)
	g.read(time.Unix(1000, 0), 0, all)
	write(26000, 200000)
	if busy, _ := g.read(time.Unix(1005, 0), 5, all); busy != 0.25 || gpuShares(all)[100] != 0.25 {
		t.Fatalf("got %v %v", busy, all)
	}
}

func TestEnginesThatCountNothing(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{card0 + "uevent": "DRIVER=panfrost"})
	link(t, root, 100, 4, "/dev/dri/renderD128")
	tree(t, root, map[string]string{info(100, 4): "drm-driver:\tpanfrost\ndrm-client-id:\t3\ndrm-engine-fragment:\t0 ns\ndrm-engine-vertex-tiler:\t0 ns"})
	g := newGraphics(root)
	g.read(time.Unix(1000, 0), 0, nil)
	if busy, _ := g.read(time.Unix(1005, 0), 5, nil); busy != -1 {
		t.Fatalf("profiling is off, so nothing is known: %v", busy)
	}
}

func TestCardOfNVIDIA(t *testing.T) {
	root := t.TempDir()
	tree(t, root, amdChip(card0, "20"))
	tree(t, root, map[string]string{card1 + "uevent": "DRIVER=nvidia\nPCI_SLOT_NAME=0000:01:00.0", card1 + "power/runtime_status": "active"})
	g := newGraphics(root)
	if busy, card := g.read(time.Unix(1000, 0), 0, nil); busy != -1 || card != nil {
		t.Fatalf("got %v %+v", busy, card)
	}
	tree(t, root, map[string]string{card1 + "power/runtime_status": "suspended"})
	if busy, _ := g.read(time.Unix(1005, 0), 5, nil); busy != 0.2 {
		t.Fatalf("asleep it does nothing: %v", busy)
	}
}

func TestNoGraphicsAtAll(t *testing.T) {
	root := t.TempDir()
	link(t, root, 100, 4, "/dev/dri/renderD128")
	g := newGraphics(root)
	if busy, card := g.read(time.Unix(1000, 0), 0, []process{{id: 100}}); busy != -1 || card != nil || len(g.holders) != 0 {
		t.Fatalf("got %v %+v %v", busy, card, g.holders)
	}
}

func TestThreadsThatStandStill(t *testing.T) {
	root := t.TempDir()
	stat := func(state string) string {
		return "7 (viewer) " + state + " 1 7 7 0 -1 4194560 500 0 2 0 150 50 0 0 20 0 3 0 8888 1000000 250"
	}
	thread := func(tid int, state string) {
		tree(t, root, map[string]string{"proc/7/task/" + strconv.Itoa(tid) + "/stat": stat(state)})
	}
	thread(7, "S")
	thread(8, "D")
	thread(9, "S")
	d := newDeep(root)
	same := times{started: 8888, ticks: 200, read: -1, write: -1}
	round := func(t times) []string {
		d.process(7, stat("S"), t, 5)
		return d.turn()
	}
	// The threads are looked at in every second reading.
	for i, want := range []int{0, 0, 0, 1, 1} {
		if got := round(same); len(got) != want {
			t.Fatalf("reading %d: got %v", i, got)
		}
	}
	moved := same
	moved.ticks++
	if got := round(moved); got != nil {
		t.Fatalf("it got on: %v", got)
	}
	// Another thread each time is a slow disk, not one that is gone.
	round(moved)
	thread(8, "S")
	thread(9, "D")
	for range 2 {
		if got := round(moved); got != nil {
			t.Fatalf("another thread: %v", got)
		}
	}
}

// What one search and one reading cost with 300 processes of 50 open files, of
// which 10 use the graphics card with 4 files each.
func BenchmarkGraphics(b *testing.B) {
	root := b.TempDir()
	path := filepath.Join(root, card0)
	os.MkdirAll(path, 0o755)
	os.WriteFile(path+"/uevent", []byte("DRIVER=i915\n"), 0o644)
	for pid := 1; pid <= 300; pid++ {
		for fd := range 50 {
			to := "/var/log/x"
			if pid <= 10 && fd < 4 {
				to = "/dev/dri/renderD128"
				os.MkdirAll(filepath.Join(root, "proc", strconv.Itoa(pid), "fdinfo"), 0o755)
				os.WriteFile(filepath.Join(root, info(pid, fd)), []byte(i915(pid*10+fd, 1, 1)), 0o644)
			}
			link(b, root, pid, fd, to)
		}
	}
	g := newGraphics(root)
	g.findCards()
	b.Run("search", func(b *testing.B) {
		for b.Loop() {
			g.findHolders()
		}
	})
	b.Run("reading", func(b *testing.B) {
		at := time.Now()
		g.read(at, 0, nil)
		for b.Loop() {
			g.read(at, 5, nil)
		}
	})
}

// What the threads cost: 1000 of them, as one look reads them.
func BenchmarkThreads(b *testing.B) {
	done := make(chan struct{})
	defer close(done)
	ready := make(chan struct{})
	for range 1000 {
		go func() {
			runtime.LockOSThread() // never unlocked, so the thread ends with it
			ready <- struct{}{}
			<-done
		}()
		<-ready
	}
	d := newDeep("/")
	for b.Loop() {
		d.waiting(os.Getpid(), 0)
	}
}
