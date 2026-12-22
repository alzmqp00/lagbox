// Package diagnose turns snapshots into one plain answer.
//
// It makes no system calls, so every rule can be tested with invented numbers.
// When the numbers do not point anywhere, it says so: a wrong culprit is worse
// than no culprit.
package diagnose

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

type Cause string

const (
	Memory   Cause = "memory"   // memory is full and spills onto the disk
	Disk     Cause = "disk"     // the disk cannot keep up
	Program  Cause = "program"  // one program takes the processor
	Crowd    Cause = "crowd"    // many programs share the processor
	Slowed   Cause = "slowed"   // the processor runs below its normal speed
	OneCore  Cause = "one-core" // one program is limited by a single core
	Graphics Cause = "graphics" // the graphics card is full
	Frozen   Cause = "frozen"   // a window does not respond
	Stutter  Cause = "stutter"  // everything stood still for a moment
	Unclear  Cause = "unclear"  // programs have to wait, and the numbers do not say why
	NoReason Cause = "none"     // nothing is overloaded
)

// Fact is one number behind the answer, with what would be normal.
type Fact struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Normal string `json:"normal"`
}

type Verdict struct {
	Cause    Cause   `json:"cause"`
	Culprit  string  `json:"culprit,omitempty"`
	Mild     bool    `json:"mild,omitempty"` // it is busy, but we measured that others hardly have to wait
	Headline string  `json:"headline"`
	Because  string  `json:"because"`
	Advice   string  `json:"advice"`
	Facts    []Fact  `json:"facts"`
	Weight   float64 `json:"weight"` // how far past the limit, for ranking
}

// Limits. They are deliberately high: a busy computer is not a slow one.
const (
	busyCPU     = 0.85
	fullMemory  = 0.10                  // share that is still free
	paging      = 100.0                 // pages per second; an old hard disk manages only about 360
	fullCommit  = 0.95                  // of memory and page file together
	waiting     = 0.3                   // of the time; 0.5 or more on a simulated computer without memory, 0.02 on a real one with 5 % free that was quick
	busyDisk    = 0.85                  //
	slowDisk    = 20 * time.Millisecond // an SSD answers in well under one
	lowSpeed    = 0.65                  // of the nominal clock
	mostOfIt    = 0.5                   // one program's share, to be called the culprit
	oneCoreFull = 0.85                  // 5.7 hours of a real record had no more programs above this than above 0.92
	fullCard    = 0.90

	// How many times longer a small piece of work takes than alone. Measured with 16
	// threads on Windows: 1.1 with 14 of them busy, 2.1 with 16, 6 with 20. On Linux
	// with 4: 1.5 with 4 busy threads, 2 with 8, 3 with 16.
	noticeable = 1.8

	// How long a program waits for its turn: 0.3 to 0.5 ms at rest, 1.3 ms when the
	// processor is nearly full.
	longWait = 4 * time.Millisecond
	// The longest single wait in 5 seconds. In 500 such intervals of normal use the
	// middle was 1 ms and the maximum 14 ms. Programs of high priority on every core
	// gave 16 to 48 ms, because Windows lets others in between. A real standstill
	// has not been measured yet; 100 ms is where a person begins to see it.
	standstill = 100 * time.Millisecond
)

// Explain returns the verdicts for a stretch of time, the most likely first.
// There is always at least one.
func Explain(s []sample.Snapshot, system string) []Verdict {
	if len(s) == 0 {
		return []Verdict{{Cause: NoReason, Headline: "No measurement is available yet.", Because: "There is no measurement for that time.", Advice: "Run `lagbox record` to start recording."}}
	}
	m := average(s)
	var out []Verdict
	for _, rule := range []func(sample.Snapshot, string) *Verdict{failing, memory, promised, disk, noRoom, slowed, processor, traffic, drivers, host, blocked, frozen, stutter, graphics, cardMemory, scanning, oneCore, network} {
		if v := rule(m, system); v != nil {
			out = append(out, *v)
		}
	}
	// A computer that is out of memory also keeps its disk busy. That is the
	// consequence, not a second problem. One that only has little memory left does not.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weight > out[j].Weight })
	if slices.ContainsFunc(out, func(v Verdict) bool { return v.Cause == Memory && !v.Mild }) {
		out = drop(out, Disk)
	}
	if len(out) == 0 {
		v := nothing(m)
		if v.Cause == Unclear { // the mean may hide what happened in the seconds that were slow
			var slow []sample.Snapshot
			for _, x := range s {
				if x.Late >= longWait {
					slow = append(slow, x)
				}
			}
			if len(slow) > 0 && len(slow) < len(s) {
				return Explain(slow, system)
			}
		}
		out = append(out, v)
	}
	// Something worse may be the reason why a window hangs. Then it is a fact.
	if out[0].Cause != Frozen {
		for _, name := range m.Hung {
			out[0].Facts = append(out[0].Facts, Fact{name, "not responding", ""})
		}
	}
	for i := range out {
		whoStarted(&out[i], m)
		if out[i].Facts == nil {
			out[i].Facts = []Fact{} // an empty list in JSON, not null
		}
	}
	return out
}

// whoStarted adds where a program comes from. "Edge WebView" means nothing to the person
// who reads it, but the program that uses it does.
func whoStarted(v *Verdict, m sample.Snapshot) {
	switch v.Cause {
	case Program, OneCore, Disk, Memory, Graphics:
	default:
		return
	}
	if v.Culprit == sample.MacOwn {
		v.Because += " macOS does not let other programs look into its own. Activity Monitor shows which one it is."
	}
	for _, p := range m.Programs {
		if p.Name == v.Culprit && p.By != "" && !sample.Browser(p.Name) { // everybody knows those
			v.Because += fmt.Sprintf(" The program was started by %s.", p.By)
		}
	}
}

func drop(v []Verdict, c Cause) []Verdict {
	out := v[:0]
	for _, x := range v {
		if x.Cause != c {
			out = append(out, x)
		}
	}
	return out
}

func memory(m sample.Snapshot, system string) *Verdict {
	if m.MemTotal == 0 {
		return nil
	}
	// A tenth of 16 GB is little. A tenth of 256 GB is more than most computers have.
	const enough = 32 << 30
	free, share := float64(m.MemFree)/float64(min(m.MemTotal, enough)), float64(m.MemFree)/float64(m.MemTotal)
	// Windows takes memory away from programs early, so that some of it always counts as
	// free: 13 % on a computer where nothing moved any more. What gives it away is that
	// pages leave and come back at the same time, and that everybody waits for them.
	thrashing := share < 0.25 && m.PageIns > paging && m.PageOuts > paging && !m.Zram && waitForPages(m) >= waiting
	if thrashing {
		// go on, whatever the free memory says
	} else if m.Alarm == 1 || m.Alarm == 0 && free >= 1.5*fullMemory && (m.Commit <= fullCommit || m.CommitLimit > 0) {
		return nil // where the system has an opinion of its own, that one counts
	}
	moved := max(m.PageIns, 0) + max(m.PageOuts, 0)
	spilling := moved > paging
	if free < fullMemory/2 && moved > 5 && m.DiskBusy >= busyDisk && m.DiskDelay >= slowDisk {
		spilling = true // a very slow disk moves only a few pages, and everybody waits for them
	}
	if !m.Zram && waitForPages(m) < waiting {
		spilling = false // nobody stands still because of those pages
	}
	v := &Verdict{Cause: Memory, Facts: []Fact{{"memory free", fmt.Sprintf("%s of %s", Bytes(m.MemFree), Bytes(m.MemTotal)), "over 10%"}}}
	if m.Commit > 0.9 { // below that it is normal and explains nothing
		name := "memory and swap used"
		if system == "Windows" {
			name = "committed memory"
		}
		v.Facts = append(v.Facts, Fact{name, Percent(m.Commit), "under 90%"})
	}
	top := most(m.Programs, func(p sample.Program) float64 { return float64(p.Memory) })
	big := top != nil && float64(top.Memory) >= 0.2*float64(m.MemTotal)
	if greedy := most(m.Programs, func(p sample.Program) float64 { return float64(p.Reserved) }); thrashing && greedy != nil && greedy.Reserved > greedy.Memory {
		// The one that wants the most has the least left of it in memory by now.
		wants := *greedy
		wants.Memory = wants.Reserved
		top, big = &wants, float64(wants.Memory) >= 0.2*float64(m.MemTotal)
	}
	if big {
		v.Culprit = top.Name
	}

	// Pages read from disk prove nothing while memory is free: that is also how
	// every large program is loaded.
	out := free < fullMemory && (spilling || m.Commit > fullCommit && free < fullMemory/2)
	if m.Alarm > 0 {
		out = m.Alarm >= 4
		spilling = out
	}
	if thrashing {
		out, spilling = true, true
	}
	if !out {
		v.Mild, v.Weight = true, 0.58
		v.Headline = "Available memory is low, but nothing is slow yet."
		v.Because = fmt.Sprintf("Only %s of %s is free.", Bytes(m.MemFree), Bytes(m.MemTotal))
		v.Advice = "No action is needed now. Avoid opening many more programs."
		if top != nil {
			v.Because += fmt.Sprintf(" The largest share, %s, is used by %s.", Bytes(top.Memory), top.Name)
		}
		whyMemory(v, m, system)
		return v
	}

	v.Headline = "Your computer is out of memory."
	if m.PageIns >= 0 {
		v.Facts = append(v.Facts, Fact{"moved to and from disk", Bytes(uint64(moved*float64(pageSize))) + "/s", "near 0"})
	}
	v.Weight = 2 + min(max(m.PageIns, 0)/2000, 2) + max(fullMemory-free, 0)
	effect := fmt.Sprintf("%s has to use the disk as extra memory, which is many times slower.", system)
	if m.Zram {
		effect = fmt.Sprintf("%s has to compress memory to make room, and that takes time.", system)
	}
	if !spilling {
		effect = "There is almost no memory left, so programs can stop responding or crash."
	}
	switch {
	case top != nil && top.Memory > m.MemTotal: // what has been moved away counts as well on macOS
		v.Because = fmt.Sprintf("%s needs %s, and there are only %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, m.MemTotal-m.MemFree, system)
	case big && thrashing:
		v.Because = fmt.Sprintf("%s needs %s of the %s in this computer. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, top.Memory, system)
	case top == nil:
		v.Because = effect
		v.Advice = "Close the programs that you do not need."
	case big:
		v.Because = fmt.Sprintf("%s holds %s of %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, top.Memory, system)
	default:
		v.Because = fmt.Sprintf("%s holds %s of %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = "No single program is the main cause. Close a few that you do not need."
	}
	whyMemory(v, m, system)
	return v
}

var pageSize = os.Getpagesize()

// waitForPages is the share of time, or more than 1 with several programs, in which
// a program stood still until a page had come from disk.
func waitForPages(m sample.Snapshot) float64 {
	if p := m.Pressure; p != nil {
		wait := p.Memory
		if m.PageIns > paging && m.PageOuts > paging { // otherwise it is somebody who works with files
			wait = max(wait, p.Disk)
		}
		if p.CPU >= 0 {
			// Linux divides by the number of cores that have something to do. One
			// program that stands still all the time counts only a quarter while
			// four cores are busy. With many cores that would make a lot out of nearly
			// nothing.
			wait *= min(max(m.CPU*float64(m.Cores), 1), 4)
		}
		return wait
	}
	if m.DiskDelay >= 0 { // as if every page were a read of its own, so this is the most
		return max(m.PageIns, 0) * m.DiskDelay.Seconds()
	}
	return 1 // unknown, so it does not count against it
}

func disk(m sample.Snapshot, system string) *Verdict {
	if m.DiskBusy < busyDisk {
		return nil
	}
	v := &Verdict{
		Cause:    Disk,
		Headline: "Your disk is overloaded.",
		Because:  "Every request to the disk has to wait. No single program could be identified as the cause.",
		Advice:   "If this happens often, check the health of the disk and how much free space it has.",
		Weight:   1 + min(float64(m.DiskDelay)/float64(200*time.Millisecond), 1),
		Facts:    []Fact{{"disk active time", Percent(m.DiskBusy), "under 50%"}},
	}
	if m.DiskDelay >= 0 {
		v.Facts = append(v.Facts, Fact{"disk response time", milliseconds(m.DiskDelay), "under 5 ms"})
	}
	if m.Disk != "" {
		v.Facts = append(v.Facts, Fact{"this disk", m.Disk, ""})
	}
	if m.DiskDelay < slowDisk {
		v.Mild, v.Weight = true, 0.55
		v.Headline = "Your disk is in constant use, but it still responds quickly."
		v.Because = "Programs that need it wait only briefly, so you may hardly notice it."
		v.Advice = "If you are copying or installing files, wait until it finishes."
	}
	defer func() { whyTheDisk(v, m) }()
	top := whoUsesTheDisk(m, system)
	if top == nil {
		return v
	}
	v.Culprit = top.Name
	moves := Bytes(uint64(top.Read + top.Write))
	v.Advice = closeIt(top.Name, fmt.Sprintf("Let %s finish, or pause it.", top.Name))
	v.Because = fmt.Sprintf("%s is reading and writing %s per second, and other programs have to wait.", top.Name, moves)
	if v.Mild {
		v.Because = fmt.Sprintf("%s is reading and writing %s per second. Other programs wait only briefly, so you may hardly notice it.", top.Name, moves)
	}
	return v
}

// whoUsesTheDisk returns the program whose traffic explains what the disk did, or nil.
//
// Windows counts everything that a program reads and writes, also from the cache in
// memory and through pipes to other programs. So somebody who moves far more than the
// disk did cannot be the one who keeps it busy, however large the number is.
//
// Linux and macOS count only what really reached the disk. There the disk may do several
// times as much as the program asked for: a Mac wrote 227 MB for 48 MB of small writes.
func whoUsesTheDisk(m sample.Snapshot, system string) *sample.Program {
	least := 0.1
	if system == "Windows" {
		least = 0.25
	}

	near := func(a, b float64) float64 {
		if a <= 0 || b <= 0 {
			return 0
		}
		return min(a, b) / max(a, b)
	}
	fits := func(p sample.Program) float64 {
		return (m.DiskRead*near(p.Read, m.DiskRead) + m.DiskWrite*near(p.Write, m.DiskWrite)) / (m.DiskRead + m.DiskWrite)
	}
	if m.DiskRead < 0 || m.DiskWrite < 0 || m.DiskRead+m.DiskWrite == 0 {
		return nil
	}
	best := most(m.Programs, fits)
	if best == nil {
		return nil
	}
	second := 0.0
	for _, p := range m.Programs {
		if p.Name != best.Name {
			second = max(second, fits(p))
		}
	}
	// The file system adds its own notes to small writes, so half is a lot.
	if f := fits(*best); f >= 0.5 || f >= least && f >= 3*second {
		return best
	}
	return nil
}

// cores writes a number of cores. Between 1 and 2 the digit after the point matters.
func cores(n float64) string {
	if n < 3 {
		return fmt.Sprintf("%.1f", n)
	}
	return fmt.Sprintf("%.0f", n)
}

// load is how busy the processor is, or -1. Where the system does not tell, the
// programs that we can see are a lower bound: the truth is that much or more.
func load(m sample.Snapshot) (share float64, words string) {
	if m.CPU >= 0 {
		return m.CPU, Percent(m.CPU)
	}
	sum := 0.0
	for _, p := range m.Programs {
		sum += p.CPU
	}
	if sum <= 0 || m.Cores == 0 {
		return -1, "unknown"
	}
	share = min(sum/float64(m.Cores), 1)
	return share, "at least " + Percent(share)
}

// slowdown is how many times longer work takes because others use the processor, or 0.
func slowdown(m sample.Snapshot) float64 {
	if m.Slower > 0 {
		return m.Slower
	}
	if m.Late > 0 { // the wait before a piece of work of 10 ms is a part of it, so this is the least
		return 1 + float64(m.Late)/float64(10*time.Millisecond)
	}
	return 0
}

func processor(m sample.Snapshot, system string) *Verdict {
	busy, words := load(m)
	if busy < busyCPU {
		return nil
	}
	used := busy * float64(m.Cores)
	facts := []Fact{{"processor load", words, "under 85%"}}
	slower := slowdown(m)
	mild := slower > 0 && slower < noticeable
	rest := "other programs get only the remaining time."
	if slower > 0 {
		facts = append(facts, Fact{"other work takes", fmt.Sprintf("%.1f times as long", slower), "1.0 times"})
		rest = fmt.Sprintf("everything else takes about %s as long.", times(slower))
	}
	if mild {
		rest = "other programs wait only briefly, so you may hardly notice it."
	}

	top := most(m.Programs, func(p sample.Program) float64 { return p.CPU })
	if top != nil && top.CPU > mostOfIt*used {
		v := &Verdict{
			Cause:    Program,
			Culprit:  top.Name,
			Mild:     mild,
			Headline: fmt.Sprintf("%s is using your whole processor.", top.Name),
			Because:  fmt.Sprintf("It keeps %s of %d cores busy, and %s", cores(top.CPU), m.Cores, rest),
			Advice:   calmDown(top.Name, system, fmt.Sprintf("If you are waiting for %s, let it finish. Otherwise, close it.", top.Name)),
			Weight:   1 + top.CPU/used,
			Facts:    append(facts, Fact{top.Name, fmt.Sprintf("%.1f of %d cores", top.CPU, m.Cores), ""}),
		}
		if top.CPU < 0.7*float64(m.Cores) {
			v.Headline = fmt.Sprintf("Your processor is fully used, mostly by %s.", top.Name)
		}
		if mild {
			v.Weight = 0.6
		}
		if sample.Antivirus(top.Name) {
			who := whoseFiles(m)
			if v.Advice = afterTheChecks(top, who); who != nil {
				v.Because += fmt.Sprintf(" It is checking the files that %s uses.", who.Name)
				v.Facts = append(v.Facts, Fact{who.Name, fmt.Sprintf("%.0f file requests per second", who.Requests), ""})
			}
		}
		return v
	}
	var names []string
	for _, f := range users(m) {
		names = append(names, f.Name)
		facts = append(facts, f)
	}
	v := &Verdict{
		Cause:    Crowd,
		Mild:     mild,
		Headline: "Too many programs are busy at the same time.",
		Because:  "Many small programs add up. The largest one could not be identified.",
		Advice:   "Close the programs that you do not need, or wait until they finish.",
		Weight:   1.2,
		Facts:    facts,
	}
	if len(names) > 0 {
		v.Because = fmt.Sprintf("No single program is the cause. The largest users are %s.", list(names))
	}
	if len(names) == 1 {
		v.Because = fmt.Sprintf("No single program is the cause. The largest user is %s.", names[0])
	}
	if slower > 0 {
		v.Because += " " + strings.ToUpper(rest[:1]) + rest[1:]
	}
	if mild {
		v.Headline, v.Weight = "Your processor is fully used.", 0.6
	}
	return v
}

// times writes a factor the way a person would say it.
func times(x float64) string {
	if x < 2.5 {
		return "twice"
	}
	return fmt.Sprintf("%.0f times", x)
}

// users lists up to three programs that use a good part of the processor.
func users(m sample.Snapshot) []Fact {
	ranked := append([]sample.Program(nil), m.Programs...)
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].CPU > ranked[j].CPU })
	var out []Fact
	for _, p := range ranked[:min(3, len(ranked))] {
		if p.CPU < 0.03*float64(m.Cores) {
			break
		}
		out = append(out, Fact{p.Name, fmt.Sprintf("%.1f of %d cores", p.CPU, m.Cores), ""})
	}
	return out
}

// oneCore is a hint, not an alarm: the computer is fine, but one program cannot
// go faster because it uses a single core.
func oneCore(m sample.Snapshot, system string) *Verdict {
	// Look at every program: one that uses eight cores must not hide one that is stuck on a single one.
	top := most(m.Programs, func(p sample.Program) float64 {
		if p.Peak < oneCoreFull || p.Peak > 1.15 || p.Full > 1 { // several full threads share the work well
			return 0
		}
		return p.Peak
	})
	busy, words := load(m)
	if top == nil || m.Cores < 2 || busy >= busyCPU {
		return nil
	}
	others := "core"
	if m.Cores > 2 {
		others = fmt.Sprintf("%d cores", m.Cores-1)
	}
	headline := fmt.Sprintf("Your computer is working normally, but %s is using a full processor core.", top.Name)
	if m.CPU < 0 { // we do not know that it is fine
		headline = fmt.Sprintf("%s is using a full processor core.", top.Name)
	}
	return &Verdict{
		Cause:    OneCore,
		Culprit:  top.Name,
		Headline: headline,
		Because:  fmt.Sprintf("One part of it keeps a whole core busy, and your other %s cannot share that work.", others),
		Advice:   calmDown(top.Name, system, fmt.Sprintf("If %s is the program that feels slow, give it time. If it stays like this without doing anything useful, restart it.", top.Name)),
		Weight:   0.5,
		Facts: []Fact{
			{top.Name, fmt.Sprintf("%s of one core", Percent(top.Peak)), ""},
			{"processor load", words, "under 85%"},
		},
	}
}

func frozen(m sample.Snapshot, _ string) *Verdict {
	if len(m.Hung) == 0 {
		return nil
	}
	name := m.Hung[0]
	v := &Verdict{
		Cause:    Frozen,
		Culprit:  name,
		Headline: fmt.Sprintf("%s has stopped responding.", name),
		Because:  "Its window has not responded for at least five seconds. The problem is in that program, not in your computer.",
		Advice:   closeIt(name, "Wait a minute in case it is opening or saving something. If nothing changes, end it in Task Manager. Unsaved work will be lost."),
		Weight:   1,
	}
	for _, p := range m.Programs {
		if p.Name == name {
			v.Facts = append(v.Facts, Fact{name, fmt.Sprintf("%.1f of %d cores", p.CPU, m.Cores), ""})
		}
	}
	return v
}

func stutter(m sample.Snapshot, _ string) *Verdict {
	if m.Worst < standstill {
		return nil
	}
	v := &Verdict{
		Cause:    Stutter,
		Headline: "Your computer paused briefly.",
		Because:  fmt.Sprintf("At the worst point, a program had to wait %.0f ms for its turn.", float64(m.Worst)/float64(time.Millisecond)),
		Advice:   "Once is not a concern. If it keeps happening, check what is busy each time.",
		Weight:   0.45, // whatever goes on all the time matters more than one moment
		Facts:    []Fact{{"longest wait", fmt.Sprintf("%.0f ms", float64(m.Worst)/float64(time.Millisecond)), "under 20 ms"}},
	}
	v.Facts = append(v.Facts, users(m)...)
	return v
}

// graphics is a hint as well: a game that uses the whole card is healthy, and only
// the person in front of it knows whether it stutters.
func graphics(m sample.Snapshot, _ string) *Verdict {
	if m.GPU < fullCard {
		return nil
	}
	v := &Verdict{
		Cause:    Graphics,
		Headline: "Your graphics card is fully used.",
		Because:  "Everything on the screen has to pass through it. No single program could be identified as using most of it.",
		Advice:   "Close windows that play video or show 3D content.",
		Weight:   0.7,
		Facts:    []Fact{{"graphics card load", Percent(m.GPU), "under 90%"}},
	}
	top := most(m.Programs, func(p sample.Program) float64 { return p.GPU })
	if top != nil && top.GPU > mostOfIt*m.GPU {
		v.Culprit = top.Name
		v.Headline = fmt.Sprintf("%s is using your whole graphics card.", top.Name)
		v.Because = "Everything on the screen has to pass through that card, so other programs get only the remaining capacity."
		if !sample.Browser(top.Name) {
			v.Advice = closeIt(top.Name, fmt.Sprintf("If %s is a game that stutters, lower the resolution or the detail settings. If it is not a game, close the window that causes this.", top.Name))
		}
		v.Facts = append(v.Facts, Fact{top.Name, Percent(top.GPU), ""})
		if m.Card != nil && m.Card.Resting {
			v.Headline = fmt.Sprintf("%s is running on the less powerful of your graphics cards.", top.Name)
			v.Because = "That card is fully used, while the more powerful one is idle."
			v.Advice = fmt.Sprintf("Choose high performance for %s in Windows Settings, under Display and then Graphics.", top.Name)
		}
	}
	if c := m.Card; c != nil && c.TooHot > 0 && c.Heat >= c.TooHot-2 {
		v.Headline = "Your graphics card is too hot and slows itself down."
		v.Advice = "Clear the air vents and remove the dust."
		v.Facts = append(v.Facts, Fact{"graphics card temperature", celsius(c.Heat), "under " + celsius(c.TooHot)})
	}
	return v
}

func nothing(m sample.Snapshot) Verdict {
	v := Verdict{
		Cause:    NoReason,
		Headline: "Nothing on this computer is overloaded.",
		Because:  "Processor, memory and disk all have spare capacity.",
		Advice:   "If it still feels slow, the cause may be the network, the graphics card or the program itself. These cannot be checked here.",
	}
	if m.GPU >= 0 {
		v.Because = "Processor, memory, disk and graphics card all have spare capacity."
		v.Advice = "If it still feels slow, the cause may be the network or the program itself. These cannot be checked here."
	}
	var hidden []string
	if m.CPU < 0 {
		hidden = append(hidden, "the processor")
	}
	if m.MemTotal == 0 {
		hidden = append(hidden, "memory")
	}
	if m.DiskBusy < 0 {
		hidden = append(hidden, "the disk")
	}
	if len(hidden) > 0 {
		v.Headline = "Nothing that was measured is overloaded, but some parts could not be measured."
		v.Because = fmt.Sprintf("This system does not report how busy %s is.", list(hidden))
		if len(hidden) > 1 {
			v.Because = fmt.Sprintf("This system does not report how busy %s are.", list(hidden))
		}
		v.Advice = "If it feels slow, the cause may be in those parts, or in the network."
	}
	if busy, words := load(m); busy >= 0 {
		v.Facts = append(v.Facts, Fact{"processor load", words, "under 85%"})
	}
	if m.MemTotal > 0 {
		v.Facts = append(v.Facts, Fact{"memory free", fmt.Sprintf("%s of %s", Bytes(m.MemFree), Bytes(m.MemTotal)), "over 10%"})
	}
	if m.DiskBusy >= 0 {
		v.Facts = append(v.Facts, Fact{"disk active time", Percent(m.DiskBusy), "under 50%"})
	}
	if m.GPU >= 0 {
		v.Facts = append(v.Facts, Fact{"graphics card load", Percent(m.GPU), "under 90%"})
	}
	if m.Late >= longWait {
		v.Cause = Unclear
		v.Headline = "Programs are waiting for the processor, but the cause could not be identified."
		v.Because = fmt.Sprintf("A program waits %s before it gets the processor, although nothing appears overloaded.", milliseconds(m.Late))
		v.Advice = "Run lagbox while it is slow, to see whether this continues."
		v.Facts = append(v.Facts, Fact{"wait for the processor", milliseconds(m.Late), "under 1 ms"})
	}
	return v
}

// ------------------------------------------------------------------ helpers

// average combines snapshots. Values that the system did not report stay unknown.
func average(s []sample.Snapshot) sample.Snapshot {
	out := s[len(s)-1]
	out.Deep = deepAverage(s)
	busiest := -1.0
	mean := func(get func(sample.Snapshot) float64) float64 {
		sum, n := 0.0, 0
		for _, x := range s {
			if v := get(x); v >= 0 {
				sum += v
				n++
			}
		}
		if n == 0 {
			return -1
		}
		return sum / float64(n)
	}
	out.CPU = mean(func(x sample.Snapshot) float64 { return x.CPU })
	out.Speed = mean(func(x sample.Snapshot) float64 { return x.Speed })
	out.Commit = mean(func(x sample.Snapshot) float64 { return x.Commit })
	out.PageIns = mean(func(x sample.Snapshot) float64 { return x.PageIns })
	out.PageOuts = mean(func(x sample.Snapshot) float64 { return x.PageOuts })
	out.GPU = mean(func(x sample.Snapshot) float64 { return x.GPU })
	out.DiskRead = mean(func(x sample.Snapshot) float64 { return x.DiskRead })
	out.DiskWrite = mean(func(x sample.Snapshot) float64 { return x.DiskWrite })
	out.DiskBusy = mean(func(x sample.Snapshot) float64 { return x.DiskBusy })
	out.DiskDelay = time.Duration(mean(func(x sample.Snapshot) float64 { return float64(x.DiskDelay) }))
	out.Late = time.Duration(max(mean(func(x sample.Snapshot) float64 {
		if x.Late == 0 {
			return -1
		}
		return float64(x.Late)
	}), 0))
	out.Slower = max(mean(func(x sample.Snapshot) float64 {
		if x.Slower == 0 {
			return -1
		}
		return x.Slower
	}), 0)
	var alarms []int
	for _, x := range s {
		alarms = append(alarms, x.Alarm)
		if x.DiskBusy > busiest {
			busiest, out.Disk = x.DiskBusy, x.Disk
		}
	}
	slices.Sort(alarms)
	out.Alarm = alarms[len(alarms)/2]

	out.Pressure = nil
	var p sample.Pressure
	known := 0.0
	for _, x := range s {
		if x.Pressure != nil {
			p.CPU, p.Memory, p.Disk = p.CPU+x.Pressure.CPU, p.Memory+x.Pressure.Memory, p.Disk+x.Pressure.Disk
			known++
		}
	}
	if known > 0 {
		out.Pressure = &sample.Pressure{CPU: p.CPU / known, Memory: p.Memory / known, Disk: p.Disk / known}
	}
	out.MemFree = uint64(max(mean(func(x sample.Snapshot) float64 { return float64(x.MemFree) }), 0))

	out.Worst, out.Hung = 0, nil
	stuck := map[string]int{}
	for _, x := range s {
		out.Worst = max(out.Worst, x.Worst)
		for _, name := range x.Hung {
			stuck[name]++
		}
	}
	for name, times := range stuck {
		if 2*times > len(s) {
			out.Hung = append(out.Hung, name)
		}
	}
	sort.Strings(out.Hung)

	sums := map[string]*sample.Program{}
	for _, x := range s {
		for _, p := range x.Programs {
			t := sums[p.Name]
			if t == nil {
				t = &sample.Program{Name: p.Name}
				sums[p.Name] = t
			}
			t.CPU += p.CPU
			t.Peak += p.Peak
			t.GPU += p.GPU
			t.Faults += p.Faults
			t.Requests += p.Requests
			if p.By != "" {
				t.By = p.By
			}
			t.Reserved = max(t.Reserved, p.Reserved)
			t.Read += p.Read
			t.Write += p.Write
			t.Memory = max(t.Memory, p.Memory)
			t.Full = max(t.Full, p.Full)
			t.Processes = max(t.Processes, p.Processes)
		}
	}
	out.Programs = nil
	n := float64(len(s)) // a program that was only there for a moment counts less
	for _, p := range sums {
		p.CPU, p.Peak, p.Read, p.Write, p.GPU, p.Faults, p.Requests = p.CPU/n, p.Peak/n, p.Read/n, p.Write/n, p.GPU/n, p.Faults/n, p.Requests/n
		out.Programs = append(out.Programs, *p)
	}
	sort.Slice(out.Programs, func(i, j int) bool { return out.Programs[i].Name < out.Programs[j].Name })
	return out
}

func most(programs []sample.Program, by func(sample.Program) float64) *sample.Program {
	var best *sample.Program
	for i := range programs {
		if p := &programs[i]; by(*p) > 0 && (best == nil || by(*p) > by(*best)) {
			best = p
		}
	}
	return best
}

// closeIt keeps us from telling somebody to close a part of the operating system, or
// what protects it.
func closeIt(name, advice string) string {
	if sample.Antivirus(name) {
		return "Do not close it, because it protects your computer. It usually finishes by itself; if it does not, restart the computer."
	}
	if sample.PartOfSystem(name) {
		return "Do not close it, because it is part of the system. It usually finishes by itself; if it does not, restart the computer."
	}
	return advice
}

// giveBack says how to get back the memory of a program.
func giveBack(p *sample.Program, n uint64, system string) string {
	if p.Name == "WSL" { // it has no window that could be closed
		return fmt.Sprintf("Save your work in WSL, then run wsl --shutdown in a terminal. That gives back up to %s and also stops Docker.", Bytes(n))
	}
	what, tabs := p.Name, ""
	if sample.Browser(p.Name) {
		what += " or some of its tabs"
		if tabs = eachTab(p.Name, system); tabs != "" {
			tabs = " " + tabs + "."
		}
	}
	return closeIt(p.Name, fmt.Sprintf("Close %s. That gives back up to %s.%s", what, Bytes(n), tabs))
}

// calmDown is for a program that keeps the processor busy. In a browser that is nearly
// always one page, and there is no need to close the others.
func calmDown(name, system, otherwise string) string {
	if tabs := eachTab(name, system); tabs != "" {
		return tabs + ", and close the busiest one."
	}
	return closeIt(name, otherwise)
}

// eachTab names the task manager inside a browser. The key is the one that the makers of
// these browsers describe for Windows and Linux; on macOS there is none.
func eachTab(name, system string) string {
	switch name {
	case "Chrome", "Chromium", "Edge", "Brave", "Vivaldi", "Firefox":
		if system != "macOS" {
			return fmt.Sprintf("Press Shift+Esc in %s to see what each tab uses", name)
		}
	}
	return ""
}

func list(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func milliseconds(d time.Duration) string {
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}

// Percent and Bytes write numbers the way a person would say them.
func Percent(x float64) string { return fmt.Sprintf("%.0f%%", 100*x) }

func Bytes(n uint64) string {
	switch {
	case n >= 10<<30:
		return fmt.Sprintf("%.0f GB", float64(n)/(1<<30))
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
}

// inPast rewrites the sentences of a verdict for something that is over. Every
// sentence of this package is covered by a test, so a new one cannot be forgotten.
func inPast(v Verdict) Verdict {
	r := strings.NewReplacer(
		"Your computer is out of", "Your computer was out of",
		" holds ", " held ",
		" has to use ", " had to use ",
		" needs ", " needed ",
		"and there are only", "and there were only",
		" has to compress ", " had to compress ",
		"that takes time", "that took time",
		"There is almost no", "There was almost no",
		"programs can stop", "programs could stop",
		"which is many times slower", "which is many times slower",
		"Your disk is overloaded", "Your disk was overloaded",
		" is reading and writing ", " was reading and writing ",
		"other programs have to wait", "other programs had to wait",
		"to the disk has to wait", "to the disk had to wait",
		"Your disk is in constant use", "Your disk was in constant use",
		"it still responds", "it still responded",
		"Programs that need it wait", "Programs that needed it waited",
		"so you may hardly notice it", "so you may hardly have noticed it",
		"Your processor has been slowed", "Your processor was slowed",
		"The processor has work to do but runs at", "The processor had work to do but ran at",
		" is using your whole processor", " was using your whole processor",
		"Your processor is fully used", "Your processor was fully used",
		" has stopped responding", " stopped responding",
		"Its window has not responded", "Its window did not respond",
		"The problem is in", "The problem was in",
		"It keeps ", "It kept ",
		"verything else takes", "verything else took",
		"ther programs wait only briefly", "ther programs waited only briefly",
		"ther programs get only", "ther programs got only",
		"Programs are waiting for the processor", "Programs were waiting for the processor",
		"A program waits ", "A program waited ",
		"before it gets the processor", "before it got the processor",
		"nothing appears overloaded", "nothing appeared overloaded",
		"Too many programs are busy", "Too many programs were busy",
		"No single program is the cause", "No single program was the cause",
		"The largest users are", "The largest users were",
		"The largest user is", "The largest user was",
		" programs add up", " programs added up",
		"Your charger appears to supply too little power for the current workload", "Your charger appeared to supply too little power for the workload at the time",
		" is too hot and slows itself down", " was too hot and slowed itself down",
		"Your processor has reached", "Your processor had reached",
		"Your virtual memory is", "Your virtual memory was",
		"Memory access is congested", "Memory access was congested",
		"A device keeps", "A device kept",
		"virtual machine runs on is busy", "virtual machine runs on was busy",
		"Your disk is full", "Your disk was full",
		"graphics card is full", "graphics card was full",
		"graphics card is fully used", "graphics card was fully used",
		"Your network is losing", "Your network was losing",
		" is waiting for a disk that does not respond", " was waiting for a disk that did not respond",
		"The processor runs at", "The processor ran at",
		"that it had a few minutes ago", "that it had had a few minutes before",
		"The computer limits", "The computer limited",
		"The processor has to pause", "The processor had to pause",
		"The system reports that it slows", "The system reported that it slowed",
		"The computer is running on battery", "The computer was running on battery",
		"computer is plugged in", "computer was plugged in",
		"battery is still draining", "battery was still draining",
		"supply cannot deliver", "supply could not deliver",
		"t slows down to protect", "t slowed down to protect",
		"It is ", "It was ",
		"A power-saving setting is limiting", "A power-saving setting was limiting",
		"battery saver is on", "battery saver was on",
		"power mode is set", "power mode was set",
		"power plan does not allow", "power plan did not allow",
		"Its power is limited", "Its power was limited",
		"does not report whether", "did not report whether",
		"a lack of power is the", "a lack of power was the",
		"Programs have reserved", "Programs had reserved",
		" can provide", " could provide",
		"They can crash as soon as they need more", "They could crash as soon as they needed more",
		"of physical memory is free", "of physical memory was free",
		"Fetching data from memory takes", "Fetching data from memory took",
		"Programs that move", "Programs that moved",
		" compete for", " competed for",
		"The probable source is", "The probable source was",
		"which is using the processor", "which was using the processor",
		"One core spends", "One core spent",
		"Sound can crackle and the mouse can stutter", "Sound could crackle and the mouse could stutter",
		"No program is the cause", "No program was the cause",
		"Programs cannot save", "Programs could not save",
		"the system cannot use", "the system could not use",
		"web pages and videos are slow although this computer itself is fine", "web pages and videos were slow although this computer itself was fine",
		"It has made no progress", "It had made no progress",
		"cannot even", "could not even",
		" drivers hold ", " drivers held ",
		"no program can use", "no program could use",
		"drivers probably does not", "drivers probably did not",
		"Your computer is working normally, but ", "Your computer was working normally, but ",
		" is using a full processor core", " was using a full processor core",
		"One part of it keeps", "One part of it kept",
		"cannot share", "could not share",
		" is checking ", " was checking ",
		" uses.", " used.",
		"The checks keep ", "The checks kept ",
		"a program that opens a file has to wait until its check is complete", "a program that opened a file had to wait until its check was complete",
	)
	v.Headline, v.Because = r.Replace(v.Headline), r.Replace(v.Because)
	if !strings.HasPrefix(v.Advice, "If ") && !strings.HasPrefix(v.Advice, "No ") && !strings.HasPrefix(v.Advice, "Once ") {
		v.Advice = "If it happens again, " + strings.ToLower(v.Advice[:1]) + v.Advice[1:]
	}
	return v
}

// Episode is a stretch of time in which one thing was wrong.
type Episode struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Verdict Verdict   `json:"verdict"`
}

const (
	window = 20 * time.Second // shorter hiccups are not worth a sentence
	gap    = 30 * time.Second // the computer slept or nobody was recording
)

// Episodes looks through a record and returns what went wrong, the worst first.
func Episodes(s []sample.Snapshot, system string) []Episode {
	var out []Episode
	start := 0
	for i := range s {
		if i > 0 && s[i].Time.Sub(s[i-1].Time) > gap {
			start = i
		}
		for s[i].Time.Sub(s[start].Time) > window {
			start++
		}
		if s[i].Time.Sub(s[start].Time) < window/2 {
			continue
		}
		v, ok := felt(Explain(s[start:i+1], system))
		if !ok {
			continue
		}
		if n := len(out) - 1; n >= 0 && out[n].Verdict.Cause == v.Cause && out[n].Verdict.Culprit == v.Culprit && s[start].Time.Sub(out[n].To) <= gap {
			out[n].To = s[i].Time
			if v.Weight > out[n].Verdict.Weight {
				out[n].Verdict = v
			}
			continue
		}
		out = append(out, Episode{s[start].Time, s[i].Time, v})
	}
	for i := range out {
		tighten(&out[i], s, system)
	}
	for i := range s {
		// A moment has no neighbours to compare with, so look at each interval alone.
		// The one after a sleep is left out: waking up takes a while.
		if i == 0 || s[i].Time.Sub(s[i-1].Time) > gap {
			continue
		}
		if v := stutter(average(s[i:i+1]), system); v != nil {
			v.Weight = 0.8 // here nothing else is said about that moment
			out = append(out, Episode{s[i-1].Time, s[i].Time, *v})
		}
	}
	for i := range out {
		out[i].Verdict = inPast(out[i].Verdict)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := out[i].Verdict.Weight, out[j].Verdict.Weight; a != b {
			return a > b
		}
		return out[i].To.Sub(out[i].From) > out[j].To.Sub(out[j].From) // the short one is the edge of the long one
	})
	return withoutEdges(out)
}

// tighten takes the good moments off both ends of an episode. It was found by looking at
// twenty seconds at a time, so it begins too early and ends too late.
func tighten(e *Episode, s []sample.Snapshot, system string) {
	first, _ := slices.BinarySearchFunc(s, e.From, func(x sample.Snapshot, t time.Time) int { return x.Time.Compare(t) })
	last, _ := slices.BinarySearchFunc(s, e.To, func(x sample.Snapshot, t time.Time) int { return x.Time.Compare(t) })
	bad := func(i int) bool {
		return slices.ContainsFunc(Explain(s[i:i+1], system), func(v Verdict) bool { return v.Cause == e.Verdict.Cause })
	}
	from, to := first, last
	for from <= last && !bad(from) {
		from++
	}
	for to > from && !bad(to) {
		to--
	}
	if from > last { // none of it is bad enough alone
		return
	}
	e.From, e.To = s[from].Time, s[to].Time
	if from > 0 && s[from].Time.Sub(s[from-1].Time) <= gap { // what a snapshot says is about the time since the one before
		e.From = s[from-1].Time
	}
}

// withoutEdges removes what is only the beginning or the end of something worse:
// while a lag builds up, the average of its first seconds can look like another cause.
func withoutEdges(sorted []Episode) []Episode {
	var out []Episode
	for _, e := range sorted {
		edge := false
		for _, worse := range out {
			if worse.Verdict.Cause == Frozen {
				continue // a window that hangs does not explain anything else
			}
			if e.From.Before(worse.To.Add(window)) && e.To.After(worse.From.Add(-window)) && e.To.Sub(e.From) <= 2*window {
				edge = true
			}
		}
		if !edge {
			out = append(out, e)
		}
	}
	return out
}
