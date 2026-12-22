package live

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/term"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

// The colours are the sixteen that every terminal has, so they fit to the ones that the
// person has chosen. The lines have those of the task manager, as in the window.
const (
	bold     = "1"
	faint    = "2"
	reversed = "7"
	red      = "31"
	green    = "32"
	yellow   = "33"
	magenta  = "35"
	cyan     = "36"
	blue     = "94"
)

var degreeColours = [...]string{view.Fine: green, view.Slight: blue, view.Noticeable: yellow, view.Severe: red}

func (l *live) paint(code, text string) string {
	if !l.colour && code != reversed || text == "" { // reversed says what is chosen, so it is no decoration
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

const (
	margin = 2

	leastColumns, leastLines = 60, 18
)

// values is the room for a number like "100%", with a gap after it.
const values = 8

// labels returns the room to the left of the graph: for the longest name of a line with its
// value, or for the name of a period below them.
func (l *live) labels() int {
	names := 10
	for _, name := range []string{"Processor", "Memory", "Disk"} {
		names = max(names, term.Width(l.text.Words(name)))
	}
	room := min(names, 16) + values
	for _, minutes := range view.Spans {
		room = max(room, term.Width(l.periodName(minutes))+2)
	}
	return min(room, 24)
}

// frame is everything on a screen of this size.
func (l *live) frame(columns, lines int, now time.Time) []string {
	if columns < leastColumns || lines < leastLines {
		return []string{term.Cut(l.text.Words("The terminal window is too small."), max(columns, 1))}
	}
	var out []string
	left := strings.Repeat(" ", margin)
	inner := columns - 2*margin
	add := func(line string) { out = append(out, left+line) }

	out = append(out, "")
	answer := l.answer()
	sign := l.paint(degreeColours[answer.Degree], l.block("█", "#")) + " "
	room := min(inner-2, 100) // longer lines are hard to read
	add(sign + l.paint(faint, answer.When))
	for _, line := range term.Wrap(answer.Headline, room) {
		add(sign + l.paint(bold, line))
	}
	// The list has to stay visible: at least its title and three lines, below the smallest graph.
	// If there is not enough room for all of it, what to do matters more than why.
	head, most := len(out), lines-2-heightOf(1)-1-4
	for _, texts := range [][]string{{answer.Because, answer.Advice, answer.Also}, {answer.Because, answer.Advice}, {answer.Advice}} {
		out = out[:head]
		for _, text := range texts {
			if text == "" {
				continue
			}
			for _, line := range term.Wrap(text, room) {
				add("  " + line)
			}
		}
		if len(out) <= most {
			break
		}
	}
	if len(out) > most {
		out = append(out[:most-1], left+"  \u2026")
	}
	for len(out) < 6 { // so that the rest does not jump
		out = append(out, "")
	}
	out = append(out, "")

	// The graph gets as much as it can use, and the list at least its title and eight lines.
	high := 1
	for left := lines - len(out) - 2 - 9; high < 5 && heightOf(high+1) <= left; high++ {
	}
	for _, line := range l.graph(inner, high, now) {
		add(line)
	}
	out = append(out, "")
	for _, line := range l.list(inner, lines-len(out)-2) {
		add(line)
	}
	for len(out) < lines-1 {
		out = append(out, "")
	}
	return append(out[:lines-1], left+l.footer(inner))
}

// heightOf returns the lines of a graph whose three parts are that high: with a gap between
// them, the marks of the slow moments and the clock.
func heightOf(high int) int {
	if high == 1 {
		return 5
	}
	return 3*high + 4
}

func (l *live) block(good, plain string) string {
	if l.blocks {
		return good
	}
	return plain
}

func (l *live) graph(width, high int, now time.Time) []string {
	minutes := view.Spans[l.span()]
	from := now.Add(-time.Duration(minutes) * time.Minute)
	labels := l.labels()
	across := width - labels
	var columns []view.Column
	var episodes []diagnose.Episode
	var reading view.Column
	l.watcher.See(func(s *watch.State) {
		columns = view.Columns(s.History.Points, from, now, across)
		episodes = s.History.Episodes
		reading = s.History.Now(now)
		if l.chosen != nil {
			reading = s.History.Mean(l.chosen.From, l.chosen.To)
		}
	})
	var out []string
	for n, lane := range []struct {
		name, colour string
		value        func(view.Column) float32
	}{
		{"Processor", cyan, func(c view.Column) float32 { return c.CPU }},
		{"Memory", magenta, func(c view.Column) float32 { return c.Memory }},
		{"Disk", green, func(c view.Column) float32 { return c.Disk }},
	} {
		if n > 0 && high > 1 { // otherwise a full line touches the one above it
			out = append(out, "")
		}
		value := "–"
		if v := lane.value(reading); reading.Known && v >= 0 {
			value = l.text.Numbers(diagnose.Percent(float64(v)))
		}
		label := term.Pad(term.Cut(l.text.Words(lane.name), labels-values), labels-values) + term.PadLeft(value, values-2) + "  "
		for i, row := range l.bars(columns, lane.value, high) {
			if i < high-1 {
				out = append(out, strings.Repeat(" ", labels)+l.paint(lane.colour, row))
			} else {
				out = append(out, label+l.paint(lane.colour, row))
			}
		}
	}
	marks := make([]view.Degree, across)
	chosen := make([]bool, across)
	place := func(t time.Time) int { return int(float64(across) * float64(t.Sub(from)) / float64(now.Sub(from))) }
	for i := len(episodes) - 1; i >= 0; i-- {
		e := episodes[i]
		for x := max(place(e.From), 0); x <= min(place(e.To), across-1); x++ {
			marks[x] = max(view.DegreeOf(e.Verdict), view.Slight)
			chosen[x] = e.Is(l.chosen)
		}
	}
	line := strings.Repeat(" ", labels)
	for x, d := range marks {
		switch {
		case d == view.Fine:
			line += " "
		case chosen[x]:
			line += l.paint(degreeColours[d], l.block("█", "#"))
		default:
			line += l.paint(degreeColours[d], l.block("▀", "="))
		}
	}
	return append(out, line, l.paint(faint, l.times(labels, across, minutes, from, now)))
}

// bars draws a line of the graph with letters that fill an eighth of their place, two
// eighths and so on, the highest row first.
func (l *live) bars(columns []view.Column, value func(view.Column) float32, high int) []string {
	steps := []rune(l.block(" ▁▂▃▄▅▆▇█", " .:-=+*#@"))
	const full = 8
	rows := make([]string, high)
	for _, c := range columns {
		v := value(c)
		filled := 0
		if c.Known && v >= 0 {
			filled = max(int(math.Round(float64(v)*full*float64(high))), 1)
		}
		for i := range rows {
			below := full * (high - 1 - i)
			rows[i] += string(steps[min(max(filled-below, 0), full)])
		}
	}
	return rows
}

// times writes the clock below the graph, and to the left of it which part is shown.
func (l *live) times(labels, across, minutes int, from, now time.Time) string {
	line := []rune(strings.Repeat(" ", across))
	for _, t := range view.Ticks(from, now) {
		text := []rune(t.Format("15:04"))
		x := int(float64(across)*float64(t.Sub(from))/float64(now.Sub(from))) - len(text)/2
		if x < 0 || x+len(text) > across || x > 0 && line[x-1] != ' ' {
			continue
		}
		copy(line[x:], text)
	}
	return term.Pad(term.Cut(l.periodName(minutes), labels-2), labels) + string(line)
}

// list is the page below the graph, with the names of all pages above it.
func (l *live) list(width, lines int) []string {
	names := []string{"Recorded events", "Measurements", "Windows event log"}[:l.pages()]
	var tabs []string
	for i, name := range names {
		name = " " + l.text.Words(name) + " "
		if i == l.page {
			name = l.paint(reversed, name)
		} else {
			name = l.paint(faint, name)
		}
		tabs = append(tabs, name)
	}
	out := []string{strings.Join(tabs, " ")}
	rows, chosen, empty := l.rows(width)
	l.room = max(lines-len(out), 1)
	if len(rows) == 0 {
		for _, line := range term.Wrap(empty, width) {
			out = append(out, l.paint(faint, line))
		}
		return out
	}
	if chosen >= 0 { // it has to stay in sight
		l.first = max(min(l.first, chosen), chosen-l.room+1)
	}
	l.first = max(min(l.first, len(rows)-l.room), 0)
	for i := l.first; i < min(l.first+l.room, len(rows)); i++ {
		if i == chosen {
			out = append(out, l.paint(reversed, term.Pad(rows[i].text, width)))
			continue
		}
		out = append(out, l.paint(degreeColours[rows[i].degree], rows[i].sign)+rows[i].text[len(rows[i].sign):])
	}
	return out
}

type row struct {
	text   string
	sign   string // the beginning of the text, which gets the colour of the degree
	degree view.Degree
}

// rows are the lines of the page, which one is chosen, and what to say when there are none.
func (l *live) rows(width int) (rows []row, chosen int, empty string) {
	chosen = -1
	sign := l.block("●", "*")
	switch l.page {
	case events:
		var all []diagnose.Episode
		l.watcher.See(func(s *watch.State) { all = s.History.Episodes })
		const when, lasting = 11, 9 // the record is a day long, so nobody needs the year
		impact, program := 12, min(max(width/5-2, 12), 24)
		event := width - 2 - when - lasting - program - impact - 6
		// What went wrong matters most. How bad it was can be seen by the colour of the sign,
		// and the answer above the graph names the program.
		const readable = 34
		if event < readable {
			event, impact = event+impact+2, 0
		}
		if event < readable {
			event, program = event+program+2, 0
		}
		for i, e := range all {
			c := l.text.Episode(e)
			if e.Is(l.chosen) {
				chosen = i
			}
			text := sign + " " + c[0][5:5+when] + term.PadLeft(c[1], lasting) + "  " + term.Pad(term.Cut(c[2], event), event)
			if program > 0 {
				text += "  " + term.Pad(term.Cut(c[3], program), program)
			}
			if impact > 0 {
				text += "  " + term.Cut(c[4], impact)
			}
			rows = append(rows, row{text, sign, view.DegreeOf(e.Verdict)})
		}
		return rows, chosen, l.text.Words("No slowdown has been recorded. Keep lagbox running, and return after the next slowdown.")
	case measurements:
		var values [][]string
		if l.chosen != nil {
			values = l.text.Facts(l.chosen.Verdict)
		} else {
			l.watcher.See(func(s *watch.State) {
				if !s.Last.Time.IsZero() {
					values = l.text.Values(s.Last)
				}
			})
		}
		name := min(width/2, 44)
		for _, v := range values {
			text := term.Pad(term.Cut(v[0], name-2), name) + term.Pad(term.Cut(v[1], 28), 30) + v[2]
			rows = append(rows, row{text: term.Cut(text, width)})
		}
	case windowsEvents:
		for _, n := range l.notes {
			c := l.text.Note(n)
			degree := view.Noticeable
			if n.Serious {
				degree = view.Severe
			}
			for i, line := range term.Wrap(c[2], width-2-16-7) {
				if i == 0 {
					rows = append(rows, row{fmt.Sprintf("%s %s %s  %s", sign, c[0], term.PadLeft(c[1], 4), line), sign, degree})
				} else {
					rows = append(rows, row{text: strings.Repeat(" ", 2+16+7) + line})
				}
			}
		}
		empty = l.text.Words(view.NoNotes(!l.notesRead.IsZero(), l.notesFailed))
	}
	return rows, chosen, empty
}

// footer names the keys, and says what is being recorded where there is room for it.
func (l *live) footer(width int) string {
	keys := [][2]string{{"↑↓", "Select"}, {"Esc", "Back"}, {"Enter", "Check"}, {"Tab", "View"}, {"P", "Period"}, {"Q", "Quit"}}
	if !l.blocks {
		keys[0][0] = "j k"
	}
	who, trouble := watch.Nobody, error(nil)
	l.watcher.See(func(s *watch.State) { who, trouble = s.Who, s.Trouble })
	note := l.text.Words(map[watch.Who]string{
		watch.Nobody: "Not recording", watch.Here: "Recording every 5 seconds. All data stays on this computer.", watch.Elsewhere: "Another lagbox is recording. All data stays on this computer.",
	}[who])
	room := width
	if trouble != nil { // the reason matters more than the keys
		room = width / 2
	}
	long := func(k [2]string) int { return term.Width(k[0]) + 1 + term.Width(l.text.Words(k[1])) + 3 }
	quit := keys[len(keys)-1]
	text, used := "", 0
	show := func(k [2]string) {
		text += l.paint(bold, k[0]) + " " + l.paint(faint, l.text.Words(k[1])) + "   "
		used += long(k)
	}
	for _, k := range keys[:len(keys)-1] {
		if used+long(k)+long(quit)-3 > room { // the way out is always there
			break
		}
		show(k)
	}
	show(quit)
	if trouble != nil {
		note = term.Cut(note+": "+trouble.Error(), max(width-used, 0))
	}
	if used+term.Width(note) <= width {
		text += strings.Repeat(" ", width-used-term.Width(note)) + l.paint(faint, note)
	}
	return text
}
