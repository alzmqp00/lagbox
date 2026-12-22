// Package view decides what people get to see: the graph, the events and how bad they
// were. The window and the terminal only draw it.
package view

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/speak"
)

// Point is one moment in the graph. Values go from 0 to 1, a negative one is unknown.
type Point struct {
	At                time.Time
	CPU, Memory, Disk float32
}

func pointOf(s sample.Snapshot) Point {
	p := Point{At: s.Time, CPU: float32(s.CPU), Memory: -1, Disk: float32(s.DiskBusy)}
	if s.MemTotal > 0 {
		p.Memory = 1 - float32(float64(s.MemFree)/float64(s.MemTotal))
	}
	return p
}

const (
	Kept   = 24 * time.Hour
	recent = 15 * time.Minute // this much is examined again and again while it grows
	most   = 3 * time.Hour    // or this much, while an episode goes on
	Hole   = 30 * time.Second // nobody recorded, or the computer slept
)

// History is what the window shows of the past.
type History struct {
	Points   []Point // oldest first
	tail     []sample.Snapshot
	settled  []diagnose.Episode // before the tail
	Episodes []diagnose.Episode // all of them, newest first
}

// Load takes over a record.
func (h *History) Load(record []sample.Snapshot) {
	h.Points = h.Points[:0]
	for _, s := range record {
		h.Points = append(h.Points, pointOf(s))
	}
	if len(record) == 0 {
		return
	}
	h.settled, h.tail = nil, slices.Clone(record)
	h.Examine()
}

func (h *History) Add(s sample.Snapshot) {
	h.Points = append(h.Points, pointOf(s))
	h.tail = append(h.tail, s)
	if first := h.Points[0]; s.Time.Sub(first.At) > Kept+time.Hour {
		i := sort.Search(len(h.Points), func(i int) bool { return s.Time.Sub(h.Points[i].At) <= Kept })
		h.Points = append([]Point(nil), h.Points[i:]...)
	}
}

// Examine looks for episodes in the tail and joins them with the older ones.
func (h *History) Examine() {
	all := diagnose.Episodes(h.tail, sample.System)
	if n := len(h.tail); n > 0 && h.tail[n-1].Time.Sub(h.tail[0].Time) > 2*recent {
		now := h.tail[n-1].Time
		edge := quiet(all, now.Add(-recent))
		whole := now.Sub(edge) <= most // otherwise it takes too much memory to wait for the end
		if !whole {
			edge = now.Add(-recent)
		}
		if i := sort.Search(n, func(i int) bool { return h.tail[i].Time.After(edge) }); i > 0 {
			over := func(e diagnose.Episode) bool { return !e.To.After(edge) }
			if !whole { // the halves are joined below
				all = append(diagnose.Episodes(h.tail[:i], sample.System), diagnose.Episodes(h.tail[i:], sample.System)...)
			}
			for _, e := range all {
				if over(e) {
					h.settled = append(h.settled, e)
				}
			}
			all = slices.DeleteFunc(all, over)
			h.settled = lately(diagnose.Join(h.settled), now)
			h.tail = slices.Clone(h.tail[i:])
		}
	}
	all = diagnose.Join(append(slices.Clone(h.settled), all...))
	if n := len(h.Points); n > 0 {
		all = lately(all, h.Points[n-1].At)
	}
	slices.Reverse(all)
	h.Episodes = all
}

// quiet returns the last moment, not later than edge, that is not close to any episode. An
// episode that is cut in two there would look different from the whole one.
func quiet(all []diagnose.Episode, edge time.Time) time.Time {
	const close = time.Minute
	for again := true; again; {
		again = false
		for _, e := range all {
			if begin := e.From.Add(-close); begin.Before(edge) && e.To.Add(close).After(edge) {
				edge, again = begin, true
			}
		}
	}
	return edge
}

// lately leaves out what is older than the record.
func lately(all []diagnose.Episode, now time.Time) []diagnose.Episode {
	return slices.DeleteFunc(all, func(e diagnose.Episode) bool { return now.Sub(e.To) > Kept })
}

// NoNotes says why no records of the system are shown.
func NoNotes(read, failed bool) string {
	switch {
	case !read:
		return "Reading the event log of Windows..."
	case failed:
		return "The event log of Windows could not be read completely."
	}
	return "Windows has recorded no overheating, crashes or disk errors in the last three months."
}

// Column is one vertical line of the graph: the mean of what was recorded in it.
type Column struct {
	CPU, Memory, Disk float32
	Known             bool // somebody recorded at that time
}

// Columns spreads the points over the width of the graph. Between two points that are
// close together the graph goes on; a hole stays empty.
func Columns(points []Point, from, to time.Time, width int) []Column {
	out := make([]Column, max(width, 0))
	if width <= 0 || !to.After(from) {
		return out
	}
	type sum struct {
		value [3]float64
		n     [3]int
	}
	sums := make([]sum, width)
	place := func(t time.Time) int { return int(float64(width) * float64(t.Sub(from)) / float64(to.Sub(from))) }
	first := sort.Search(len(points), func(i int) bool { return !points[i].At.Before(from) })
	last := -1
	var before time.Time
	for _, p := range points[first:] {
		x := place(p.At)
		if x < 0 || x >= width {
			continue
		}
		for i, v := range []float32{p.CPU, p.Memory, p.Disk} {
			if v >= 0 {
				sums[x].value[i] += float64(min(v, 1))
				sums[x].n[i]++
			}
		}
		out[x].Known = true
		if last >= 0 && p.At.Sub(before) <= Hole {
			for y := last + 1; y < x; y++ {
				sums[y], out[y].Known = sums[last], true
			}
		}
		last, before = x, p.At
	}
	for x := range out {
		mean := func(i int) float32 {
			if sums[x].n[i] == 0 {
				return -1
			}
			return float32(sums[x].value[i] / float64(sums[x].n[i]))
		}
		out[x].CPU, out[x].Memory, out[x].Disk = mean(0), mean(1), mean(2)
	}
	return out
}

// Spans is how much of the past can be shown, in minutes.
var Spans = []int{10, 60, 24 * 60}

// Span is how many minutes are shown when nobody has chosen: ten in the beginning, so
// that a new graph is not almost empty.
func (h *History) Span() int {
	if n := len(h.Points); n > 0 && h.Points[n-1].At.Sub(h.Points[0].At) > time.Duration(Spans[0])*time.Minute {
		return Spans[1]
	}
	return Spans[0]
}

// Now is the newest measurement, if it is not too old.
func (h *History) Now(at time.Time) Column {
	if n := len(h.Points); n > 0 && at.Sub(h.Points[n-1].At) <= Hole {
		p := h.Points[n-1]
		return Column{p.CPU, p.Memory, p.Disk, true}
	}
	return Column{CPU: -1, Memory: -1, Disk: -1}
}

// Mean is what was recorded between two moments. Every point is about the time before it, so
// the one at the beginning does not count, unless it is the only one.
func (h *History) Mean(from, to time.Time) Column {
	first := sort.Search(len(h.Points), func(i int) bool { return h.Points[i].At.After(from) })
	last := sort.Search(len(h.Points), func(i int) bool { return h.Points[i].At.After(to) })
	if first == last && first > 0 {
		first--
	}
	return Columns(h.Points[first:max(last, first)], from, to.Add(time.Second), 1)[0]
}

// Ticks returns the times that are written below the graph.
func Ticks(from, to time.Time) []time.Time {
	step := 2 * time.Minute
	switch span := to.Sub(from); {
	case span > 12*time.Hour:
		step = 4 * time.Hour
	case span > 2*time.Hour:
		step = time.Hour
	case span > 30*time.Minute:
		step = 10 * time.Minute
	}
	var out []time.Time
	from = from.Local()
	midnight := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	for t := midnight.Add(from.Sub(midnight).Truncate(step)); !t.After(to); t = t.Add(step) {
		if !t.Before(from) {
			out = append(out, t)
		}
	}
	return out
}

// Degree says how bad something is, or was. It decides about the icon, the colour in the
// graph and the word in the list.
type Degree int

const (
	Fine Degree = iota
	Slight
	Noticeable
	Severe
)

func DegreeOf(v diagnose.Verdict) Degree {
	switch v.Cause {
	case diagnose.NoReason, diagnose.OneCore:
		return Fine
	case diagnose.Memory, diagnose.Promised, diagnose.NoRoom, diagnose.Failing: // programs fail, or data is in danger
		if !v.Mild {
			return Severe
		}
	case diagnose.Disk:
		if v.Weight >= 1.9 { // every request takes a fifth of a second or longer
			return Severe
		}
	}
	if v.Mild {
		return Slight
	}
	return Noticeable
}

func (t Text) Impact(d Degree) string {
	return t.Words([...]string{Fine: "None", Slight: "Slight", Noticeable: "Noticeable", Severe: "Severe"}[d])
}

// Text gives the words of the window in one language.
type Text struct{ speak.Language }

func (t Text) Lasting(d time.Duration) string {
	switch {
	case d < 90*time.Second:
		return fmt.Sprintf(t.Words("%.0f s"), max(d.Seconds(), 1))
	case d < 90*time.Minute:
		return fmt.Sprintf(t.Words("%.0f min"), d.Minutes())
	}
	return t.Numbers(fmt.Sprintf(t.Words("%.1f h"), d.Hours()))
}

func (t Text) Episode(e diagnose.Episode) []string {
	culprit := "–"
	if e.Verdict.Culprit != "" {
		culprit = t.Name(e.Verdict.Culprit)
	}
	headline := t.Sentence(e.Verdict.Headline)
	for _, then := range []string{"當時", "当时"} { // the date next to it says already that this is over
		headline = strings.TrimSpace(strings.TrimPrefix(headline, then))
	}
	return []string{e.From.Local().Format("2006-01-02 15:04:05"), t.Lasting(e.To.Sub(e.From)), headline, culprit, t.Impact(DegreeOf(e.Verdict))}
}

func (t Text) Note(n notes.Note) []string {
	return []string{n.Time.Local().Format("2006-01-02 15:04"), fmt.Sprint(n.Count), t.Sentence(n.Text)}
}

// Answer is what stands at the top, in the language of the reader.
type Answer struct {
	When                      string // what it is about
	Headline, Because, Advice string
	Also                      string // a second thing that is wrong, or ""
	Degree                    Degree
}

// About tells an event of the past.
func (t Text) About(e diagnose.Episode) Answer {
	when := fmt.Sprintf(t.Words("%s, duration %s"), e.From.Local().Format("2006-01-02 15:04:05"), t.Lasting(e.To.Sub(e.From)))
	return t.answer(when, e.Verdict)
}

// Current tells how the computer is. Without a verdict it is still being examined.
func (t Text) Current(verdicts []diagnose.Verdict, checked time.Time) Answer {
	if len(verdicts) == 0 {
		return Answer{When: t.Words("Current state"), Headline: t.Words("Checking the computer..."), Because: t.Words("This takes about four seconds.")}
	}
	a := t.answer(fmt.Sprintf(t.Words("Current state, checked at %s"), checked.Format("15:04:05")), verdicts[0])
	if len(verdicts) > 1 {
		a.Also = fmt.Sprintf(t.Words("Also: %s"), t.Sentence(verdicts[1].Headline))
	}
	return a
}

// Failed tells why there is no answer. The words are those of the system.
func (t Text) Failed(err error) Answer {
	return Answer{When: t.Words("Current state"), Headline: err.Error(), Degree: Noticeable}
}

func (t Text) answer(when string, v diagnose.Verdict) Answer {
	return Answer{When: when, Headline: t.Sentence(v.Headline), Because: t.Sentence(v.Because), Advice: t.Sentence(v.Advice), Degree: DegreeOf(v)}
}

// Facts lists what was behind the answer about something that is over.
func (t Text) Facts(v diagnose.Verdict) [][]string {
	var out [][]string
	for _, f := range v.Facts {
		f = t.Fact(f)
		out = append(out, []string{f.Name, f.Value, f.Normal})
	}
	return out
}

// Values lists everything that was measured, for people who want to see the numbers.
func (t Text) Values(s sample.Snapshot) [][]string {
	var out [][]string
	add := func(known bool, name, value, normal string) {
		if known {
			out = append(out, []string{t.Words(name), t.Numbers(value), t.Fact(diagnose.Fact{Normal: normal}).Normal})
		}
	}
	percent, bytes := diagnose.Percent, diagnose.Bytes
	of := func(part, whole uint64) string { return bytes(part) + " / " + bytes(whole) }
	below := func(limit string) string { return "under " + limit }
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond)) }

	add(s.CPU >= 0, "Processor load", percent(s.CPU), below("85%"))
	add(s.Speed > 0, "Processor speed (relative to nominal)", percent(s.Speed), "")
	if p := s.Power; p != nil {
		add(p.Limit > 0, "Guaranteed processor performance", percent(p.Limit), "100%")
		add(p.Watts > 0, "Processor power", fmt.Sprintf("%.1f W", p.Watts), "")
		add(p.MaxWatts > 0, "Long-term power limit", fmt.Sprintf("%.0f W", p.MaxWatts), "")
		// Many mainboards report a constant. A low value proves nothing, so it is not shown.
		add(p.Heat >= 40, "Processor temperature", fmt.Sprintf("%.0f °C", p.Heat), below("90 °C"))
	}
	add(s.Late > 0, "Scheduling delay", ms(s.Late), below("1 ms"))
	add(s.Drivers > 0, "Interrupts and drivers (busiest core)", percent(s.Drivers), below("10%"))
	add(s.MemTotal > 0, "Available memory", of(s.MemFree, s.MemTotal), "over 10%")
	add(s.CommitLimit > 0 && s.Commit >= 0, "Committed virtual memory", of(uint64(s.Commit*float64(s.CommitLimit)), s.CommitLimit), below("90%"))
	add(s.SwapSize > 0, "Page file in use", of(s.SwapUsed, s.SwapSize), "")
	add(s.PageIns >= 0, "Pages read from disk", fmt.Sprintf("%.0f /s", max(s.PageIns, 0)), "")
	add(s.PageOuts >= 0, "Pages written to disk", fmt.Sprintf("%.0f /s", max(s.PageOuts, 0)), "")
	add(s.Fetch > 0, "Memory latency", fmt.Sprintf("%.0f ns", s.Fetch), below("160 ns"))
	add(s.DiskBusy >= 0, "Disk active time", percent(s.DiskBusy), below("50%"))
	add(s.DiskBusy >= 0 && s.DiskDelay > 0, "Disk response time", ms(s.DiskDelay), below("5 ms"))
	add(s.DiskRead >= 0, "Disk transfer (read / write)", bytes(uint64(max(s.DiskRead, 0)))+"/s / "+bytes(uint64(max(s.DiskWrite, 0)))+"/s", "")
	if d := s.Drive; d != nil {
		normal := ""
		if d.TooHot > 0 {
			normal = below(fmt.Sprintf("%.0f °C", d.TooHot))
		}
		add(d.Heat > 0, "Disk temperature", fmt.Sprintf("%.0f °C", d.Heat), normal)
	}
	add(s.SystemSize > 0, "Free space on the system disk", of(s.SystemFree, s.SystemSize), "over 5%")
	add(s.GPU >= 0, "Graphics load", percent(max(s.GPU, 0)), below("90%"))
	if c := s.Card; c != nil {
		add(c.Memory > 0, "Graphics memory", of(c.Used, c.Memory), below("90%"))
		add(c.Heat > 0, "Graphics temperature", fmt.Sprintf("%.0f °C", c.Heat), "")
	}
	add(s.Sent > 0, "Packets sent again", fmt.Sprintf("%.1f%%", 100*s.Resent), below("1%"))
	return out
}

// Report is what somebody pastes into a message when they ask for help. The last
// snapshot is left out when the report is about something that is over.
func (t Text) Report(v diagnose.Verdict, when string, last sample.Snapshot, episodes []diagnose.Episode, version string) string {
	var b strings.Builder
	line := func(parts ...string) { b.WriteString(strings.Join(parts, "\t") + "\r\n") }
	line("lagbox " + version + "  " + when)
	line()
	for _, s := range []string{v.Headline, v.Because, v.Advice} {
		if s != "" {
			line(t.Sentence(s))
		}
	}
	line()
	for _, row := range t.Facts(v) {
		line(row...)
	}
	if !last.Time.IsZero() {
		line()
		for _, row := range t.Values(last) {
			line(row...)
		}
	}
	if len(episodes) > 0 {
		line()
		for _, e := range episodes[:min(len(episodes), 20)] {
			line(t.Episode(e)...)
		}
	}
	return b.String()
}
