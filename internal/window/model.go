// Package window is the graphical side of lagbox. It uses only what Windows brings
// along: its own controls, fonts, icons and colours.
package window

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/speak"
)

// point is one moment in the graph. Values go from 0 to 1, a negative one is unknown.
type point struct {
	at                time.Time
	cpu, memory, disk float32
}

func pointOf(s sample.Snapshot) point {
	p := point{at: s.Time, cpu: float32(s.CPU), memory: -1, disk: float32(s.DiskBusy)}
	if s.MemTotal > 0 {
		p.memory = 1 - float32(float64(s.MemFree)/float64(s.MemTotal))
	}
	return p
}

const (
	kept   = 24 * time.Hour
	recent = 15 * time.Minute // this much is examined again and again while it grows
	hole   = 30 * time.Second // nobody recorded, or the computer slept
)

// history is what the window shows of the past.
type history struct {
	points   []point // oldest first
	tail     []sample.Snapshot
	settled  []diagnose.Episode // before the tail
	episodes []diagnose.Episode // all of them, newest first
}

// load takes over a record.
func (h *history) load(record []sample.Snapshot) {
	h.points = h.points[:0]
	for _, s := range record {
		h.points = append(h.points, pointOf(s))
	}
	if len(record) == 0 {
		return
	}
	edge := record[len(record)-1].Time.Add(-recent)
	i := sort.Search(len(record), func(i int) bool { return record[i].Time.After(edge) })
	h.settled = diagnose.Episodes(record[:i], sample.System)
	h.tail = append([]sample.Snapshot(nil), record[i:]...)
	h.examine()
}

func (h *history) add(s sample.Snapshot) {
	h.points = append(h.points, pointOf(s))
	h.tail = append(h.tail, s)
	if first := h.points[0]; s.Time.Sub(first.at) > kept+time.Hour {
		i := sort.Search(len(h.points), func(i int) bool { return s.Time.Sub(h.points[i].at) <= kept })
		h.points = append([]point(nil), h.points[i:]...)
	}
}

// examine looks for episodes in the tail and joins them with the older ones.
func (h *history) examine() {
	if n := len(h.tail); n > 0 && h.tail[n-1].Time.Sub(h.tail[0].Time) > 2*recent {
		edge := h.tail[n-1].Time.Add(-recent)
		i := sort.Search(n, func(i int) bool { return h.tail[i].Time.After(edge) })
		h.settled = join(h.settled, diagnose.Episodes(h.tail[:i], sample.System))
		h.tail = append([]sample.Snapshot(nil), h.tail[i:]...)
	}
	all := join(h.settled, diagnose.Episodes(h.tail, sample.System))
	if n := len(h.points); n > 0 {
		oldest := h.points[n-1].at.Add(-kept)
		i := 0
		for i < len(all) && all[i].To.Before(oldest) {
			i++
		}
		all = all[i:]
	}
	h.episodes = h.episodes[:0:0]
	for i := len(all) - 1; i >= 0; i-- {
		h.episodes = append(h.episodes, all[i])
	}
}

// join puts episodes in the order of time and makes one of two halves that were cut
// apart by the edge of the tail.
func join(a, b []diagnose.Episode) []diagnose.Episode {
	all := append(append([]diagnose.Episode(nil), a...), b...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].From.Before(all[j].From) })
	var out []diagnose.Episode
	for _, e := range all {
		if n := len(out) - 1; n >= 0 && out[n].Verdict.Cause == e.Verdict.Cause && out[n].Verdict.Culprit == e.Verdict.Culprit && e.From.Sub(out[n].To) <= hole {
			if e.To.After(out[n].To) {
				out[n].To = e.To
			}
			if e.Verdict.Weight > out[n].Verdict.Weight {
				out[n].Verdict = e.Verdict
			}
			continue
		}
		out = append(out, e)
	}
	return out
}

// column is one vertical line of the graph: the mean of what was recorded in it.
type column struct {
	cpu, memory, disk float32
	known             bool // somebody recorded at that time
}

// columns spreads the points over the width of the graph. Between two points that are
// close together the graph goes on; a hole stays empty.
func columns(points []point, from, to time.Time, width int) []column {
	out := make([]column, max(width, 0))
	if width <= 0 || !to.After(from) {
		return out
	}
	type sum struct {
		value [3]float64
		n     [3]int
	}
	sums := make([]sum, width)
	place := func(t time.Time) int { return int(float64(width) * float64(t.Sub(from)) / float64(to.Sub(from))) }
	first := sort.Search(len(points), func(i int) bool { return !points[i].at.Before(from) })
	last := -1
	var before time.Time
	for _, p := range points[first:] {
		x := place(p.at)
		if x < 0 || x >= width {
			continue
		}
		for i, v := range []float32{p.cpu, p.memory, p.disk} {
			if v >= 0 {
				sums[x].value[i] += float64(min(v, 1))
				sums[x].n[i]++
			}
		}
		out[x].known = true
		if last >= 0 && p.at.Sub(before) <= hole {
			for y := last + 1; y < x; y++ {
				sums[y], out[y].known = sums[last], true
			}
		}
		last, before = x, p.at
	}
	for x := range out {
		mean := func(i int) float32 {
			if sums[x].n[i] == 0 {
				return -1
			}
			return float32(sums[x].value[i] / float64(sums[x].n[i]))
		}
		out[x].cpu, out[x].memory, out[x].disk = mean(0), mean(1), mean(2)
	}
	return out
}

// spans is how much of the past can be shown, in minutes.
var spans = []int{10, 60, 24 * 60}

// span is how many minutes are shown when nobody has chosen: ten in the beginning, so
// that a new graph is not almost empty.
func (h *history) span() int {
	if n := len(h.points); n > 0 && h.points[n-1].at.Sub(h.points[0].at) > time.Duration(spans[0])*time.Minute {
		return spans[1]
	}
	return spans[0]
}

// mean is what was recorded between two moments.
func (h *history) mean(from, to time.Time) column {
	first := sort.Search(len(h.points), func(i int) bool { return !h.points[i].at.Before(from) })
	last := sort.Search(len(h.points), func(i int) bool { return h.points[i].at.After(to) })
	return columns(h.points[first:max(last, first)], from, to.Add(time.Second), 1)[0]
}

// ticks returns the times that are written below the graph.
func ticks(from, to time.Time) []time.Time {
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

// degree says how bad something is, or was. It decides about the icon, the colour in the
// graph and the word in the list.
type degree int

const (
	fine degree = iota
	slight
	noticeable
	severe
)

func degreeOf(v diagnose.Verdict) degree {
	switch v.Cause {
	case diagnose.NoReason, diagnose.OneCore:
		return fine
	case diagnose.Graphics: // a game that uses the whole card is healthy
		return slight
	case diagnose.Memory, diagnose.Promised, diagnose.NoRoom, diagnose.Failing: // programs fail, or data is in danger
		if !v.Mild {
			return severe
		}
	case diagnose.Disk:
		if v.Weight >= 1.9 { // every request takes a fifth of a second or longer
			return severe
		}
	}
	if v.Mild {
		return slight
	}
	return noticeable
}

func (t text) impact(d degree) string {
	return t.Words([...]string{fine: "None", slight: "Slight", noticeable: "Noticeable", severe: "Severe"}[d])
}

// text gives the words of the window in one language.
type text struct{ speak.Language }

func (t text) lasting(d time.Duration) string {
	switch {
	case d < 90*time.Second:
		return fmt.Sprintf(t.Words("%.0f s"), max(d.Seconds(), 1))
	case d < 90*time.Minute:
		return fmt.Sprintf(t.Words("%.0f min"), d.Minutes())
	}
	return fmt.Sprintf(t.Words("%.1f h"), d.Hours())
}

func (t text) episode(e diagnose.Episode) []string {
	culprit := "–"
	if e.Verdict.Culprit != "" {
		culprit = t.Name(e.Verdict.Culprit)
	}
	headline := t.Sentence(e.Verdict.Headline)
	if t.Is("zh-TW") { // the date next to it says already that this is over
		headline = strings.TrimSpace(strings.TrimPrefix(headline, "當時"))
	}
	return []string{e.From.Local().Format("2006-01-02 15:04:05"), t.lasting(e.To.Sub(e.From)), headline, culprit, t.impact(degreeOf(e.Verdict))}
}

func (t text) note(n notes.Note) []string {
	return []string{n.Time.Local().Format("2006-01-02 15:04"), fmt.Sprint(n.Count), t.Sentence(n.Text)}
}

// facts lists what was behind the answer about something that is over.
func (t text) facts(v diagnose.Verdict) [][]string {
	var out [][]string
	for _, f := range v.Facts {
		f = t.Fact(f)
		out = append(out, []string{f.Name, f.Value, f.Normal})
	}
	return out
}

// values lists everything that was measured, for people who want to see the numbers.
func (t text) values(s sample.Snapshot) [][]string {
	var out [][]string
	add := func(known bool, name, value, normal string) {
		if known {
			out = append(out, []string{t.Words(name), value, normal})
		}
	}
	percent, bytes := diagnose.Percent, diagnose.Bytes
	of := func(part, whole uint64) string { return bytes(part) + " / " + bytes(whole) }
	below := func(limit string) string { return "< " + limit }
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond)) }

	add(s.CPU >= 0, "Processor load", percent(s.CPU), below("85 %"))
	add(s.Speed > 0, "Processor speed (relative to nominal)", percent(s.Speed), "")
	if p := s.Power; p != nil {
		add(p.Limit > 0, "Guaranteed processor performance", percent(p.Limit), "100 %")
		add(p.Watts > 0, "Processor power", fmt.Sprintf("%.1f W", p.Watts), "")
		add(p.MaxWatts > 0, "Long-term power limit", fmt.Sprintf("%.0f W", p.MaxWatts), "")
		// Many mainboards report a constant. A low value proves nothing, so it is not shown.
		add(p.Heat >= 40, "Processor temperature", fmt.Sprintf("%.0f °C", p.Heat), below("90 °C"))
	}
	add(s.Late > 0, "Scheduling delay", ms(s.Late), below("1 ms"))
	add(s.Drivers > 0, "Interrupts and drivers (busiest core)", percent(s.Drivers), below("10 %"))
	add(s.MemTotal > 0, "Available memory", of(s.MemFree, s.MemTotal), "> 10 %")
	add(s.CommitLimit > 0 && s.Commit >= 0, "Committed virtual memory", of(uint64(s.Commit*float64(s.CommitLimit)), s.CommitLimit), below("90 %"))
	add(s.SwapSize > 0, "Page file in use", of(s.SwapUsed, s.SwapSize), "")
	add(s.PageIns >= 0, "Pages read from disk", fmt.Sprintf("%.0f /s", max(s.PageIns, 0)), "")
	add(s.PageOuts >= 0, "Pages written to disk", fmt.Sprintf("%.0f /s", max(s.PageOuts, 0)), "")
	add(s.Fetch > 0, "Memory latency", fmt.Sprintf("%.0f ns", s.Fetch), below("160 ns"))
	add(s.DiskBusy >= 0, "Disk active time", percent(s.DiskBusy), below("50 %"))
	add(s.DiskBusy >= 0 && s.DiskDelay > 0, "Disk response time", ms(s.DiskDelay), below("5 ms"))
	add(s.DiskRead >= 0, "Disk transfer (read / write)", bytes(uint64(max(s.DiskRead, 0)))+"/s / "+bytes(uint64(max(s.DiskWrite, 0)))+"/s", "")
	if d := s.Drive; d != nil {
		normal := ""
		if d.TooHot > 0 {
			normal = below(fmt.Sprintf("%.0f °C", d.TooHot))
		}
		add(d.Heat > 0, "Disk temperature", fmt.Sprintf("%.0f °C", d.Heat), normal)
	}
	add(s.SystemSize > 0, "Free space on the system disk", of(s.SystemFree, s.SystemSize), "> 5 %")
	add(s.GPU >= 0, "Graphics load", percent(max(s.GPU, 0)), below("90 %"))
	if c := s.Card; c != nil {
		add(c.Memory > 0, "Graphics memory", of(c.Used, c.Memory), below("90 %"))
		add(c.Heat > 0, "Graphics temperature", fmt.Sprintf("%.0f °C", c.Heat), "")
	}
	add(s.Sent > 0, "Packets sent again", fmt.Sprintf("%.1f %%", 100*s.Resent), below("1 %"))
	return out
}

// report is what somebody pastes into a message when they ask for help. The last
// snapshot is left out when the report is about something that is over.
func (t text) report(v diagnose.Verdict, when string, last sample.Snapshot, episodes []diagnose.Episode, version string) string {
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
	for _, row := range t.facts(v) {
		line(row...)
	}
	if !last.Time.IsZero() {
		line()
		for _, row := range t.values(last) {
			line(row...)
		}
	}
	if len(episodes) > 0 {
		line()
		for _, e := range episodes[:min(len(episodes), 20)] {
			line(t.episode(e)...)
		}
	}
	return b.String()
}
