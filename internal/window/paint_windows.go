package window

import (
	"fmt"
	"math"
	"syscall"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

const (
	centred  = 0x1
	middle   = 0x4
	wrapped  = 0x10
	oneLine  = 0x20
	measure  = 0x400
	noPrefix = 0x800
)

// write draws a text and returns how high it is.
func (a *app) write(dc, font uintptr, colour uintptr, s string, r rect, flags uintptr) int {
	old := gdi("SelectObject", dc, font)
	gdi("SetTextColor", dc, colour)
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0
	}
	h := int(int32(user("DrawTextW", dc, ptr(&u[0]), -1, ptr(&r), flags|noPrefix)))
	gdi("SelectObject", dc, old)
	return h
}

func fillRect(dc uintptr, r rect, colour uintptr) {
	brush := gdi("CreateSolidBrush", colour)
	user("FillRect", dc, ptr(&r), brush)
	gdi("DeleteObject", brush)
}

// fillBand marks a slow moment. People who need a high contrast have only one colour for it,
// so there the pattern says how bad it was.
func (a *app) fillBand(dc uintptr, r rect, d view.Degree) {
	if style, ok := map[view.Degree]uintptr{view.Noticeable: 5, view.Slight: 3}[d]; ok && a.colours.hatched { // crossed, or in one direction
		hatch(dc, r, style, a.colours.bands[d], a.colours.paper)
		return
	}
	fillRect(dc, r, a.colours.bands[d])
}

func hatch(dc uintptr, r rect, style, colour, below uintptr) {
	brush := gdi("CreateHatchBrush", style, colour)
	gdi("SetBkColor", dc, below)
	user("FillRect", dc, ptr(&r), brush)
	gdi("DeleteObject", brush)
}

func outline(dc uintptr, r rect, colour uintptr) {
	brush := gdi("CreateSolidBrush", colour)
	user("FrameRect", dc, ptr(&r), brush)
	gdi("DeleteObject", brush)
}

// wide returns how much room a text needs.
func (a *app) wide(dc, font uintptr, s string) int {
	old := gdi("SelectObject", dc, font)
	defer gdi("SelectObject", dc, old)
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0
	}
	var size position
	gdi("GetTextExtentPoint32W", dc, ptr(&u[0]), uintptr(len(u)-1), ptr(&size))
	return int(size.x)
}

// lanes are the three lines of the graph. Their colours are in colours.lanes.
var lanes = []string{"Processor", "Memory", "Disk"}

const buttonWidth = 140

func (a *app) paintGraph(dc uintptr) {
	g := a.graph
	to := time.Now()
	from := to.Add(-time.Duration(view.Spans[a.spanIndex()]) * time.Minute)
	var cols []view.Column
	var episodes []diagnose.Episode
	reading, young := view.Column{CPU: -1, Memory: -1, Disk: -1}, false
	a.watcher.See(func(s *watch.State) {
		h := &s.History
		cols = view.Columns(h.Points, from, to, g.w())
		episodes = h.Episodes
		young = len(h.Points) < 12
		switch {
		case a.hover >= 0 && a.hover < len(cols):
			reading = cols[a.hover]
		case a.selection != nil:
			reading = h.Mean(a.selection.From, a.selection.To)
		default:
			reading = h.Now(to)
		}
	})
	place := func(t time.Time) int32 {
		return g.left + int32(float64(g.w())*float64(t.Sub(from))/float64(to.Sub(from)))
	}

	pen := func(colour uintptr) (drop func()) {
		p := gdi("CreatePen", 0, 1, colour)
		old := gdi("SelectObject", dc, p)
		return func() { gdi("SelectObject", dc, old); gdi("DeleteObject", p) }
	}
	line := func(x1, y1, x2, y2 int32) {
		gdi("MoveToEx", dc, uintptr(x1), uintptr(y1), 0)
		gdi("LineTo", dc, uintptr(x2), uintptr(y2))
	}
	gap := int32(a.px(8))
	high := (int32(g.h()) - 2*gap) / 3
	for i, name := range lanes {
		lane := a.colours.lanes[i]
		r := rect{g.left, g.top + int32(i)*(high+gap), g.right, g.top + int32(i)*(high+gap) + high}
		fillRect(dc, r, a.colours.empty) // where nobody recorded
		if a.colours.hatched {
			hatch(dc, r, 2, a.colours.grid, a.colours.empty)
		}
		value := func(c view.Column) float32 { return []float32{c.CPU, c.Memory, c.Disk}[i] }
		top := func(v float32) int32 { return r.bottom - 1 - int32(math.Round(float64(v)*float64(high-2))) }
		start := -1
		for x := 0; x <= len(cols); x++ {
			known := x < len(cols) && cols[x].Known
			if known && start < 0 {
				start = x
			} else if !known && start >= 0 {
				fillRect(dc, rect{g.left + int32(start), r.top, g.left + int32(x), r.bottom}, a.colours.paper)
				start = -1
			}
		}
		drop := pen(lane.below)
		for x, c := range cols {
			if v := value(c); c.Known && v >= 0 {
				line(g.left+int32(x), top(v), g.left+int32(x), r.bottom)
			}
		}
		drop()
		for n := len(episodes) - 1; n >= 0; n-- {
			e := episodes[n]
			band := rect{max(place(e.From), g.left), r.top, max(place(e.To), place(e.From)+int32(a.px(3))), r.bottom}
			if band.right <= g.left {
				continue
			}
			a.fillBand(dc, band, max(view.DegreeOf(e.Verdict), view.Slight))
		}
		drop = pen(a.colours.grid)
		line(g.left, r.top+high/2, g.right, r.top+high/2)
		for _, t := range view.Ticks(from, to) {
			line(place(t), r.top, place(t), r.bottom)
		}
		drop()
		drop = pen(lane.line)
		before := int32(-1)
		for x, c := range cols {
			v := value(c)
			if !c.Known || v < 0 {
				before = -1
				continue
			}
			at, y := g.left+int32(x), top(v)
			if before < 0 {
				before = y
			}
			line(at, min(y, before), at, max(y, before)+1)
			before = y
		}
		drop()
		border := gdi("CreateSolidBrush", lane.line)
		user("FrameRect", dc, ptr(&r), border)
		gdi("DeleteObject", border)

		label := rect{int32(a.px(16)), r.top, g.left - int32(a.px(8)), r.bottom}
		half := label
		half.bottom = r.top + high/2
		a.write(dc, a.fontBody, a.colours.words, a.tr(name), half, oneLine|0x8)
		half.top, half.bottom = half.bottom, r.bottom
		now := "–"
		if v := value(reading); reading.Known && v >= 0 {
			now = a.text.Numbers(diagnose.Percent(float64(v)))
		}
		a.write(dc, a.fontBody, a.colours.grey, now, half, oneLine)
	}
	if young {
		s := a.tr("The graph fills while lagbox is running.")
		half, centre, top := int32(a.wide(dc, a.fontBody, s)/2+a.px(8)), (g.left+g.right)/2, g.top+high+gap
		sheet := rect{centre - half, top + high/2 - int32(a.px(10)), centre + half, top + high/2 + int32(a.px(10))}
		fillRect(dc, sheet, a.colours.empty) // without the lines behind it
		a.write(dc, a.fontBody, a.colours.grey, s, sheet, centred|middle|oneLine)
	}
	if a.selection != nil {
		x1, x2 := max(place(a.selection.From), g.left), max(place(a.selection.To), place(a.selection.From)+int32(a.px(3)))
		if x2 > g.left {
			r := rect{x1 - 1, g.top - int32(a.px(3)), x2 + 1, g.bottom + int32(a.px(3))}
			brush := gdi("CreateSolidBrush", a.colours.frame)
			user("FrameRect", dc, ptr(&r), brush)
			gdi("DeleteObject", brush)
		}
	}
	if a.hover >= 0 {
		drop := pen(a.colours.hover)
		line(g.left+int32(a.hover), g.top, g.left+int32(a.hover), g.bottom)
		drop()
	}
	below := g.bottom + int32(a.px(3))
	for _, t := range view.Ticks(from, to) {
		x := place(t)
		half := int32(a.px(24))
		if x-half < g.left || x+half > g.right {
			continue
		}
		a.write(dc, a.fontSmall, a.colours.grey, t.Format("15:04"), rect{x - half, below, x + half, below + int32(a.px(16))}, centred|oneLine)
	}
}

// paintLegend says what the numbers on the left are about and what the colours mean.
func (a *app) paintLegend(dc uintptr) {
	g := a.graph
	row := rect{int32(a.px(16 + 150 + 14)), g.top - int32(a.px(33)), g.right, g.top - int32(a.px(33-24))}
	about := a.tr("Current values")
	switch {
	case a.hover >= 0:
		to := time.Now()
		span := time.Duration(view.Spans[a.spanIndex()]) * time.Minute
		at := to.Add(-span + time.Duration(float64(span)*float64(a.hover)/float64(max(g.w(), 1))))
		about = fmt.Sprintf(a.tr("Values at %s"), at.Format("15:04:05"))
	case a.selection != nil:
		about = a.tr("Average during this event")
	}
	a.write(dc, a.fontBody, a.colours.grey, about, row, oneLine|middle)

	x := g.right
	box := int32(a.px(11))
	for _, d := range []view.Degree{view.Severe, view.Noticeable, view.Slight} {
		name := a.text.Impact(d)
		w := int32(a.wide(dc, a.fontSmall, name))
		a.write(dc, a.fontSmall, a.colours.grey, name, rect{x - w, row.top, x, row.bottom}, oneLine|middle)
		x -= w + int32(a.px(5)) + box
		middleOf := (row.top + row.bottom - box) / 2
		square := rect{x, middleOf, x + box, middleOf + box}
		a.fillBand(dc, square, d)
		edge := gdi("CreateSolidBrush", a.colours.edge)
		user("FrameRect", dc, ptr(&square), edge)
		gdi("DeleteObject", edge)
		x -= int32(a.px(14))
	}
}

func (a *app) paint() {
	var p painting
	a.paintOn(user("BeginPaint", a.window, ptr(&p)))
	user("EndPaint", a.window, ptr(&p))
}

func (a *app) paintOn(screen uintptr) {
	var all rect
	user("GetClientRect", a.window, ptr(&all))
	if all.w() == 0 || all.h() == 0 {
		return
	}
	// Everything is painted in memory first, so that nothing flickers.
	dc := gdi("CreateCompatibleDC", screen)
	picture := gdi("CreateCompatibleBitmap", screen, uintptr(all.w()), uintptr(all.h()))
	old := gdi("SelectObject", dc, picture)
	gdi("SetBkMode", dc, 1)
	fillRect(dc, all, a.colours.back)
	user("DrawIconEx", dc, a.px(16), a.px(16), a.icons[a.sign], a.px(32), a.px(32), 0, 0, 3)
	fillRect(dc, rect{0, a.graph.top - int32(a.px(41)), all.right, a.graph.top - int32(a.px(40))}, a.colours.line)
	a.paintLegend(dc)
	a.paintGraph(dc)
	gdi("BitBlt", screen, 0, 0, uintptr(all.w()), uintptr(all.h()), dc, 0, 0, 0xCC0020)
	gdi("SelectObject", dc, old)
	gdi("DeleteObject", picture)
	gdi("DeleteDC", dc)
}

func (a *app) repaint() { user("InvalidateRect", a.window, 0, 0) }

// layout puts everything in its place. The answer comes first and takes the room that
// its text needs.
func (a *app) layout() {
	var all rect
	user("GetClientRect", a.window, ptr(&all))
	if all.w() == 0 || a.list == 0 {
		return
	}
	y := a.answer(all.w())
	move := func(c uintptr, x, y, w, h int) {
		user("MoveWindow", c, uintptr(x), uintptr(y), uintptr(max(w, 0)), uintptr(max(h, 0)), 1)
	}
	edge := a.px(16)
	move(a.check, all.w()-edge-a.px(buttonWidth), a.px(14), a.px(buttonWidth), a.px(28))
	move(a.back, all.w()-edge-a.px(buttonWidth), a.px(14+28+6), a.px(buttonWidth), a.px(28))
	show := uintptr(0)
	if a.selection != nil {
		show = 5
	}
	user("ShowWindow", a.back, show)
	y += a.px(8)
	move(a.span, edge, y, a.px(150), a.px(200))
	y += a.px(33)
	names := a.px(68) // the widest name beside the graph; some languages have long ones
	screen := user("GetDC", a.window)
	for _, name := range lanes {
		names = max(names, a.wide(screen, a.fontBody, a.tr(name)))
	}
	user("ReleaseDC", a.window, screen)
	a.graph = rect{int32(edge + names + a.px(10)), int32(y), int32(all.w() - edge), int32(y + a.px(150))}
	y += a.px(150 + 26)
	user("SendMessageW", a.status, msgSize, 0, 0)
	var bar rect
	user("GetClientRect", a.status, ptr(&bar))
	parts := [2]int32{int32(max(all.w()-a.px(250), a.px(200))), -1}
	user("SendMessageW", a.status, 0x404, 2, ptr(&parts))
	low := all.h() - bar.h() - a.px(8)
	move(a.tabs, a.px(8), y, all.w()-a.px(16), low-y)
	inner := rect{int32(a.px(8)), int32(y), int32(all.w() - a.px(8)), int32(low)}
	user("SendMessageW", a.tabs, 0x1328, 0, ptr(&inner))
	user("SetWindowPos", a.list, 0, uintptr(inner.left), uintptr(inner.top), uintptr(max(inner.w(), 0)), uintptr(max(inner.h(), 0)), 0x4) // the order decides what the Tab key does
	a.stretch()
	a.statusLine()
	a.repaint()
}

func (a *app) statusLine() {
	who, since, trouble := watch.Nobody, time.Time{}, error(nil)
	a.watcher.See(func(s *watch.State) {
		if who, trouble = s.Who, s.Trouble; len(s.History.Points) > 0 {
			since = s.History.Points[0].At
		}
	})
	left := a.tr("Not recording")
	switch who {
	case watch.Here:
		left = a.tr("Recording every 5 seconds. All data stays on this computer.")
	case watch.Elsewhere:
		left = a.tr("Another lagbox is recording. All data stays on this computer.")
	}
	if trouble != nil {
		left += ": " + trouble.Error()
	}
	right := ""
	if !since.IsZero() {
		right = fmt.Sprintf(a.tr("Record since %s"), since.Local().Format("2006-01-02 15:04"))
	}
	a.setStatus(0, left)
	a.setStatus(1, right)
}

func (a *app) setStatus(part int, s string) {
	if a.bar[part] != s {
		a.bar[part] = s
		user("SendMessageW", a.status, 0x40B, part, ptr(wide(" "+s)))
	}
}
