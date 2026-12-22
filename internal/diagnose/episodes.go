package diagnose

import (
	"slices"
	"sort"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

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
			v.Weight = weighMoment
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
