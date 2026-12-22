package diagnose

import (
	"math"
	"slices"
	"sort"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// Episode is a stretch of time in which one thing was wrong. Several can overlap.
type Episode struct {
	From     time.Time        `json:"from"`
	To       time.Time        `json:"to"`
	Ongoing  bool             `json:"ongoing,omitempty"` // it had not ended when the record did
	Verdict  Verdict          `json:"verdict"`           // in the past tense
	Measured *sample.Snapshot `json:"measured"`          // the numbers of its worst moment

	present Verdict       // the same while it goes on
	turns   bool          // several programs took turns, so the verdict is about the whole
	longest time.Duration // of those turns
	worst   [2]int        // the snapshots of its worst moment
}

// Present is the verdict for somebody who asks while it is still going on.
func (e Episode) Present() Verdict { return e.present }

// Is tells whether two episodes are the same one, also when it has gone on meanwhile. Two
// different ones can begin at the same moment.
func (e Episode) Is(other *Episode) bool {
	return other != nil && e.From.Equal(other.From) && e.present.family() == other.present.family()
}

func (e Episode) lasts() time.Duration { return e.To.Sub(e.From) }

const (
	window = 20 * time.Second // shorter hiccups are not worth a sentence
	gap    = 30 * time.Second // the computer slept or nobody was recording
	turn   = 3 * time.Minute  // programs that are the busiest for less than this may be taking turns
)

// Episodes looks through a record and returns what went wrong, the most important first.
func Episodes(s []sample.Snapshot, system string) []Episode {
	hole := func(i int) bool { return i == 0 || s[i].Time.Sub(s[i-1].Time) > gap } // before i
	var all []Episode
	start := 0
	for i := range s {
		if hole(i) {
			start = i
		}
		for s[i].Time.Sub(s[start].Time) > window {
			start++
		}
		if s[i].Time.Sub(s[start].Time) < window/2 { // the first seconds alone say little
			continue
		}
		for n, v := range serious(Explain(s[start:i+1], system)) {
			if n > 0 && v.Mild {
				continue // next to something worse, nobody notices this
			}
			all = append(all, Episode{From: s[start].Time, To: s[i].Time, present: v, worst: [2]int{start, i + 1}})
		}
	}
	all = Join(all)
	for i := range all {
		all[i].tighten(s, system)
		all[i].Ongoing = s[len(s)-1].Time.Sub(all[i].To) < window/2 && all[i].present.Cause != Killed // that takes no time
	}
	for i := range all { // where one program follows another, the first moments of both look alike
		for j := range all {
			if a, b := &all[i], &all[j]; a.present.family() == b.present.family() && a.From.Before(b.From) && a.To.After(b.From) {
				a.To = b.From
			}
		}
	}
	for i := range s {
		// A moment has no neighbours to compare with, so look at each interval alone.
		// The one after a sleep is left out: waking up takes a while.
		if hole(i) {
			continue
		}
		if m := average(s[i : i+1]); m.Worst >= standstill {
			v := stutter(m, system)
			if v == nil {
				continue
			}
			v.Weight = weighMoment
			all = append(all, Episode{From: s[i].Time.Add(-m.Worst), To: s[i].Time, present: *v, worst: [2]int{i, i + 1}})
		}
	}
	for i := range all {
		measured := average(s[all[i].worst[0]:all[i].worst[1]])
		all[i].Verdict, all[i].Measured = inPast(all[i].present), &measured
	}
	Rank(all)
	return withoutEdges(all)
}

// serious leaves out what is only a hint.
func serious(all []Verdict) []Verdict {
	return slices.DeleteFunc(slices.Clone(all), func(v Verdict) bool { return v.hint() })
}

// family is what two verdicts have in common when only the program differs. One program that
// fills the processor and many that do it together are the same trouble.
func (v Verdict) family() Cause {
	if v.Cause == Crowd {
		return Program
	}
	return v.Cause
}

// Join puts episodes in the order of time, and makes one of those that belong together: the
// same trouble with the same program, or programs that take turns. In a build, the compiler
// and the linker are the busiest one after the other, but it is one hour of a full processor.
func Join(all []Episode) []Episode {
	// The same program first, because how long it kept going decides whether it took turns.
	return join(join(all, false), true)
}

func join(all []Episode, turns bool) []Episode {
	sort.SliceStable(all, func(i, j int) bool { return all[i].From.Before(all[j].From) })
	var out []Episode
next:
	for _, e := range all {
		for i := len(out) - 1; i >= 0; i-- {
			o := &out[i]
			if e.From.Sub(o.To) > gap || o.present.family() != e.present.family() {
				continue
			}
			same := o.present.Cause == e.present.Cause && o.present.Culprit == e.present.Culprit
			if !same && (!turns || min(o.part(), e.part()) >= turn) {
				continue
			}
			longest := max(o.part(), e.part()) // before they become one
			if o.turns = o.turns || e.turns || !same; o.turns {
				o.longest = longest
			}
			if e.To.After(o.To) {
				o.To = e.To
			}
			o.Ongoing = o.Ongoing || e.Ongoing
			if e.present.Weight > o.present.Weight {
				o.present, o.worst, o.Verdict, o.Measured = e.present, e.worst, e.Verdict, e.Measured
			}
			continue next
		}
		out = append(out, e)
	}
	return out
}

// part is how long the longest turn of an episode was, or all of it when there were none.
func (e Episode) part() time.Duration {
	if e.turns {
		return e.longest
	}
	return e.lasts()
}

// tighten takes the good moments off both ends of an episode. It was found by looking at
// twenty seconds at a time, so it begins too early and ends too late.
func (e *Episode) tighten(s []sample.Snapshot, system string) {
	place := func(at time.Time) int {
		i, _ := slices.BinarySearchFunc(s, at, func(x sample.Snapshot, t time.Time) int { return x.Time.Compare(t) })
		return i
	}
	first, last := place(e.From), place(e.To)
	about := func(all []Verdict) int {
		return slices.IndexFunc(all, func(v Verdict) bool { return v.family() == e.present.family() })
	}
	bad := func(i int) bool { return about(Explain(s[i:i+1], system)) >= 0 }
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
	if e.turns { // the worst moment was that of one program, but the whole was not
		all := Explain(s[from:to+1], system)
		if i := about(all); i >= 0 {
			all[i].Weight = max(all[i].Weight, e.present.Weight)
			e.present, e.worst = all[i], [2]int{from, to + 1}
		}
	}
}

// matter is how much an episode matters. Something that lasts sixteen times as long counts
// twice, so two hours of a full processor come before half a minute of a worse one, but not
// before a minute in which nothing moved at all.
func (e Episode) matter() float64 {
	return e.present.Weight * (1 + math.Log2(max(e.lasts().Seconds()/30, 1))/4)
}

// Rank puts the most important episode first.
func Rank(all []Episode) {
	sort.SliceStable(all, func(i, j int) bool { return all[i].matter() > all[j].matter() })
}

// withoutEdges removes what is only the beginning or the end of something worse:
// while a lag builds up, the average of its first seconds can look like another cause.
// Something that only lasted longer is not worse.
func withoutEdges(sorted []Episode) []Episode {
	var out []Episode
	for _, e := range sorted {
		edge := slices.ContainsFunc(out, func(worse Episode) bool {
			return worse.present.Cause != Frozen && worse.present.Weight >= e.present.Weight && // a window that hangs does not explain anything else
				e.From.Before(worse.To.Add(window)) && e.To.After(worse.From.Add(-window)) && e.lasts() <= 2*window
		})
		if !edge {
			out = append(out, e)
		}
	}
	return out
}
