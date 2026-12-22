// Package diagnose turns snapshots into one plain answer.
//
// It makes no system calls, so every rule can be tested with invented numbers.
// When the numbers do not point anywhere, it says so: a wrong culprit is worse
// than no culprit.
package diagnose

import (
	"fmt"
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
	manyAgain   = 2500.0                // pages per second, 10 MB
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
	for _, rule := range []func(sample.Snapshot, string) *Verdict{failing, memory, killed, promised, disk, noRoom, slowed, processor, traffic, drivers, host, blocked, frozen, stutter, graphics, cardMemory, scanning, oneCore, ports, network} {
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
		if rest, ok := strings.CutPrefix(out[i].Headline, "Your computer is working normally, but "); ok && i > 0 {
			out[i].Headline = rest // below something worse, it is not. This begins with the name of a program
		}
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

func disk(m sample.Snapshot, system string) *Verdict {
	if m.DiskBusy < busyDisk {
		return nil
	}
	v := &Verdict{
		Cause:    Disk,
		Headline: "Your disk is overloaded.",
		Because:  "Every request to the disk has to wait. No single program could be identified as the cause.",
		Advice:   "If this happens often, check the health of the disk and how much free space it has.",
		Weight:   weighDisk + min(float64(m.DiskDelay)/float64(200*time.Millisecond), 1),
		Facts:    []Fact{{"disk active time", Percent(m.DiskBusy), "under 50%"}},
	}
	if m.DiskDelay >= 0 {
		v.Facts = append(v.Facts, Fact{"disk response time", milliseconds(m.DiskDelay), "under 5 ms"})
	}
	if m.Disk != "" {
		v.Facts = append(v.Facts, Fact{"this disk", m.Disk, ""})
	}
	if m.DiskDelay < slowDisk {
		v.Mild, v.Weight = true, weighMildDisk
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
		return strings.TrimSuffix(fmt.Sprintf("%.1f", n), ".0")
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
			Weight:   weighProgram + top.CPU/used,
			Facts:    append(facts, Fact{top.Name, fmt.Sprintf("%.1f of %d cores", top.CPU, m.Cores), ""}),
		}
		if top.CPU < 0.7*float64(m.Cores) {
			v.Headline = fmt.Sprintf("Your processor is fully used, mostly by %s.", top.Name)
		}
		if mild {
			v.Weight = weighMildProgram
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
		Weight:   weighCrowd,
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
		v.Headline, v.Weight = "Your processor is fully used.", weighMildProgram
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
		Advice:   calmDown(top.Name, system, fmt.Sprintf("If %s is the program that feels slow, give it time. If it stays like this without doing anything useful, save your work in it, close it and open it again.", top.Name)),
		Weight:   weighOneCore,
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
		Advice:   closeIt(name, "Wait a minute in case it is opening or saving something. If nothing changes, press Ctrl+Shift+Esc to open Task Manager and end it there. Unsaved work will be lost."),
		Weight:   weighFrozen,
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
		Weight:   weighStutter,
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
		Mild:     true,
		Weight:   weighCard,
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
		v.Mild, v.Weight = false, weighHotCard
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

func most(programs []sample.Program, by func(sample.Program) float64) *sample.Program {
	var best *sample.Program
	for i := range programs {
		if p := &programs[i]; by(*p) > 0 && (best == nil || by(*p) > by(*best)) {
			best = p
		}
	}
	return best
}

func list(names []string) string {
	names = slices.Clone(names)
	for i, n := range names { // a translation takes the list apart again
		names[i] = strings.ReplaceAll(strings.ReplaceAll(n, " and ", " & "), ", ", " ")
	}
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
