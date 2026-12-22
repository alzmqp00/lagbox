package sample

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Linux tells about graphics cards in two places. Every user may read what the driver
// of AMD says about a card under /sys/class/drm. And for the own programs of a user,
// most drivers count in /proc/<pid>/fdinfo how long every engine has worked for them:
// https://docs.kernel.org/gpu/drm-usage-stats.html
//
// The driver of NVIDIA does neither. Its numbers need its own library, so they stay
// unknown.

const (
	search = 30 * time.Second // how often to look for new cards and new programs
	doze   = 15 * time.Second // longer than a card takes to fall asleep
)

type graphicsReader struct {
	root    string // "/" outside of tests
	sought  time.Time
	cards   []*gpuCard
	holders map[int][]string // the open files of a graphics card, by process
	last    map[gpuClient]map[string]engineCount
}

type gpuCard struct {
	dir, hwmon, driver, pdev string

	own   bool // it has memory of its own
	busy  float64
	until time.Time // left alone until then, so that it can fall asleep
}

// gpuClient is one opening of a card. Several files, even of several processes, can
// lead to the same one.
type gpuClient struct {
	pdev string
	id   uint64
}

type engineCount struct {
	ns            uint64 // time that the engine has worked for this client
	cycles, total uint64 // or the same in clock ticks, next to all ticks that passed
	capacity      uint64 // engines of this kind
}

func newGraphics(root string) *graphicsReader { return &graphicsReader{root: root} }

func (g *graphicsReader) path(name string) string { return filepath.Join(g.root, name) }

// read returns the load of the busiest engine, -1 when nobody tells, and the card
// with memory of its own. It gives the processes their share of that engine.
func (g *graphicsReader) read(now time.Time, elapsed float64, all []process) (float64, *Card) {
	if g.sought.IsZero() || now.Sub(g.sought) >= search {
		g.sought = now
		g.findCards()
		g.findHolders()
	}

	busy := -1.0
	counted := map[string]bool{} // cards that say their load themselves
	var card *Card
	unknown := false
	for _, c := range g.cards {
		asleep := word(c.dir+"/power/runtime_status") == "suspended"
		if c.driver == "nvidia" {
			unknown = unknown || !asleep
			continue
		}
		rests := asleep || now.Before(c.until)
		if load, ok := c.load(rests); ok {
			counted[c.pdev] = true
			busy = max(busy, load)
			// A second card of a laptop is off most of the time. Asking it again
			// and again would keep it on and empty the battery.
			if !rests && load == 0 && len(g.cards) > 1 && word(c.dir+"/power/control") == "auto" {
				c.until = now.Add(doze)
			}
		}
		if !c.own {
			continue
		}
		found := &Card{
			Memory:  number(word(c.dir + "/mem_info_vram_total")),
			Used:    number(word(c.dir + "/mem_info_vram_used")),
			Spilled: number(word(c.dir + "/mem_info_gtt_used")),
		}
		// The sensors of a sleeping card would wake it up.
		if !rests {
			found.Heat, found.TooHot = cardSensors(c.hwmon)
		}
		if found.Memory > 0 && (card == nil || found.Memory > card.Memory) {
			card = found
		}
	}

	use := g.engines(elapsed)
	best, most := gpuEngine{}, -1.0
	totals := map[gpuEngine]float64{}
	for engine, byProcess := range use {
		for _, share := range byProcess {
			totals[engine] += share
		}
		total := totals[engine]
		if total > most || total == most && engine.less(best) {
			best, most = engine, total
		}
		if !counted[engine.pdev] {
			busy = max(busy, min(total, 1))
		}
	}
	for i := range all {
		all[i].gpu = min(use[best][int(all[i].id)], 1)
	}
	// A card that nobody can see into may be the one that is full.
	if unknown && busy < 0.9 {
		busy = -1
	}
	return busy, card
}

// load is what the driver says that the card is doing right now.
func (c *gpuCard) load(rests bool) (float64, bool) {
	if c.driver != "amdgpu" {
		return 0, false
	}
	if rests {
		return 0, true
	}
	percent, err := strconv.ParseUint(word(c.dir+"/gpu_busy_percent"), 10, 64)
	if err != nil || percent > 100 {
		return 0, false
	}
	return float64(percent) / 100, true
}

func (g *graphicsReader) findCards() {
	old := g.cards
	g.cards = nil
	dirs, _ := filepath.Glob(g.path("sys/class/drm/card*"))
	for _, dir := range dirs {
		// The connectors are called card0-HDMI-A-1 and the like.
		if _, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(dir), "card")); err != nil {
			continue
		}
		c := &gpuCard{dir: dir + "/device"}
		for _, line := range strings.Split(word(c.dir+"/uevent"), "\n") {
			switch name, value, _ := strings.Cut(line, "="); name {
			case "DRIVER":
				c.driver = value
			case "PCI_SLOT_NAME":
				c.pdev = value
			}
		}
		if hwmon, _ := filepath.Glob(c.dir + "/hwmon/hwmon*"); len(hwmon) > 0 {
			c.hwmon = hwmon[0]
		}
		c.own = c.driver == "amdgpu" && ownMemory(c.hwmon)
		for _, o := range old {
			if o.dir == c.dir && o.pdev == c.pdev {
				c.until = o.until
			}
		}
		g.cards = append(g.cards, c)
	}
}

// ownMemory tells a card from a graphics chip inside the processor. Both report
// "VRAM", but that of the chip is only a part of the ordinary memory, and its size
// says nothing: it can be 16 GB.
//
// The driver shows the voltage of the north bridge (in1, "vddnb") only for a chip
// inside a processor, and fans, the clock of the memory (freq2, "mclk") and the
// temperature of the hottest spot only for a card:
// https://docs.kernel.org/gpu/amdgpu/thermal.html
// Without any sign of either kind it is not called a card.
func ownMemory(hwmon string) bool {
	if hwmon == "" || exists(hwmon+"/in1_label") || exists(hwmon+"/in1_input") {
		return false
	}
	return exists(hwmon+"/fan1_input") || word(hwmon+"/freq2_label") == "mclk" || word(hwmon+"/temp2_label") == "junction"
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// cardSensors returns the temperature that is closest to its limit, and that limit.
// A card measures at its edge and at its hottest spot, each with a limit of its own.
func cardSensors(hwmon string) (heat, tooHot float64) {
	if hwmon == "" {
		return 0, 0
	}
	for _, i := range []string{"1", "2"} { // the third one is the memory of the card
		prefix := hwmon + "/temp" + i
		now, limit := degrees(word(prefix+"_input")), degrees(word(prefix+"_crit"))
		if limit < 40 {
			limit = 0
		}
		if now == 0 {
			continue
		}
		if heat == 0 || limit > 0 && (tooHot == 0 || limit-now < tooHot-heat) {
			heat, tooHot = now, limit
		}
	}
	return heat, tooHot
}

// ------------------------------------------------------------------ programs

// findHolders looks through the open files of all processes for graphics cards.
// Only the own ones can be seen. That takes a while, so it is not done every time.
func (g *graphicsReader) findHolders() {
	g.holders = map[int][]string{}
	if len(g.cards) == 0 {
		return
	}
	for _, name := range names(g.path("proc")) {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		dir := g.path("proc/" + name + "/fd")
		for _, fd := range names(dir) {
			if to, err := os.Readlink(dir + "/" + fd); err == nil && strings.HasPrefix(to, "/dev/dri/") {
				g.holders[pid] = append(g.holders[pid], fd)
			}
		}
	}
}

// names lists a folder without sorting it or asking about every entry.
func names(dir string) []string {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	out, _ := f.Readdirnames(-1)
	return out
}

type gpuEngine struct{ pdev, name string }

// less decides between two equally busy engines, so that it is always the same one.
func (a gpuEngine) less(b gpuEngine) bool {
	return a.pdev < b.pdev || a.pdev == b.pdev && a.name < b.name
}

// engines returns the part of every engine that every process used since the last
// call. An engine that nobody has ever used is left out: some drivers list their
// engines and count nothing unless that is switched on.
func (g *graphicsReader) engines(elapsed float64) map[gpuEngine]map[int]float64 {
	out := map[gpuEngine]map[int]float64{}
	now := map[gpuClient]map[string]engineCount{}
	pids := make([]int, 0, len(g.holders))
	for pid := range g.holders {
		pids = append(pids, pid)
	}
	slices.Sort(pids) // a shared client goes to the oldest process
	for _, pid := range pids {
		for _, fd := range g.holders[pid] {
			text, err := read(g.path("proc/" + strconv.Itoa(pid) + "/fdinfo/" + fd))
			if err != nil {
				continue
			}
			client, counts, ok := parseDRM(text)
			if _, seen := now[client]; !ok || seen {
				continue
			}
			now[client] = counts
			before, ok := g.last[client]
			if !ok || elapsed <= 0 {
				continue
			}
			for name, c := range counts {
				old, ok := before[name]
				share, ok2 := engineShare(old, c, elapsed)
				if !ok || !ok2 {
					continue
				}
				engine := gpuEngine{client.pdev, name}
				if out[engine] == nil {
					out[engine] = map[int]float64{}
				}
				out[engine][pid] += share
			}
		}
	}
	g.last = now
	return out
}

func engineShare(old, now engineCount, elapsed float64) (float64, bool) {
	capacity := float64(max(now.capacity, 1))
	switch {
	case now.total > 0: // ticks
		if now.cycles == 0 || now.total <= old.total || now.cycles < old.cycles {
			return 0, now.cycles > 0
		}
		return min(float64(now.cycles-old.cycles)/float64(now.total-old.total)/capacity, 1), true
	case now.ns > 0:
		// The counters of some drivers go back a little now and then.
		if now.ns < old.ns {
			return 0, true
		}
		return min(float64(now.ns-old.ns)/1e9/elapsed/capacity, 1), true
	}
	return 0, false
}

// parseDRM reads the fdinfo of a file of a graphics card. ok is false for files of
// drivers that count nothing.
func parseDRM(text string) (client gpuClient, engines map[string]engineCount, ok bool) {
	engines = map[string]engineCount{}
	capacity := map[string]uint64{}
	for _, line := range strings.Split(text, "\n") {
		key, value, _ := strings.Cut(line, ":")
		f := strings.Fields(value)
		if !strings.HasPrefix(key, "drm-") || len(f) == 0 {
			continue
		}
		n := number(f[0])
		set := func(name string, change func(*engineCount)) {
			c := engines[name]
			change(&c)
			engines[name] = c
		}
		if key == "drm-client-id" {
			client.id, ok = n, true
		} else if key == "drm-pdev" {
			client.pdev = f[0]
		} else if name, found := strings.CutPrefix(key, "drm-engine-capacity-"); found {
			capacity[name] = n
		} else if name, found := strings.CutPrefix(key, "drm-engine-"); found {
			set(name, func(c *engineCount) { c.ns = n })
		} else if name, found := strings.CutPrefix(key, "drm-total-cycles-"); found {
			set(name, func(c *engineCount) { c.total = n })
		} else if name, found := strings.CutPrefix(key, "drm-cycles-"); found {
			set(name, func(c *engineCount) { c.cycles = n })
		}
	}
	for name, c := range engines {
		c.capacity = capacity[name]
		engines[name] = c
	}
	return client, engines, ok && len(engines) > 0
}
