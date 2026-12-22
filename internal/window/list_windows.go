package window

import (
	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

func (a *app) columns() {
	for user("SendMessageW", a.list, 0x101C, 0, 0) != 0 {
	}
	defer a.stretch()
	user("SetWindowTextW", a.labels[1], ptr(wide(a.tr([]string{"Recorded events", "Measurements", "Windows event log"}[a.page]))))
	type column struct {
		name  string
		width int
		right bool
	}
	var all []column
	switch a.page {
	case pageEpisodes:
		all = []column{{"Date and time", 150, false}, {"Duration", 70, true}, {"Event", 330, false}, {"Program", 130, false}, {"Impact", 90, false}}
	case pageValues:
		all = []column{{"Item", 300, false}, {"Value", 200, false}, {"Normal range", 120, false}}
	case pageEvents:
		all = []column{{"Last occurred", 140, false}, {"Count", 60, true}, {"Description", 560, false}}
	}
	for i, c := range all {
		l := listColumn{mask: 1 | 2 | 4, width: int32(a.px(c.width)), text: wide(a.tr(c.name))}
		if c.right {
			l.format = 1
		}
		user("SendMessageW", a.list, 0x1061, uintptr(i), ptr(&l))
	}
}

// stretch gives the column with the sentences all the room that the others leave.
func (a *app) stretch() {
	var all rect
	user("GetClientRect", a.list, ptr(&all))
	others, wide := 0, [3]int{pageEpisodes: 2, pageValues: 1, pageEvents: 2}[a.page]
	for i := range [3]int{pageEpisodes: 5, pageValues: 3, pageEvents: 3}[a.page] {
		if i != wide {
			others += int(user("SendMessageW", a.list, 0x101D, uintptr(i), 0))
		}
	}
	bar := int(user("GetSystemMetrics", 2)) // room for the scroll bar, whether it is there or not
	user("SendMessageW", a.list, 0x101E, uintptr(wide), uintptr(max(all.w()-others-bar, a.px(180))))
}

// fill writes the rows. When their number has not changed only the texts are replaced,
// so that nothing flickers and nobody loses the place.
func (a *app) fill() {
	type row struct {
		cells []string
		sign  view.Degree
		signs bool
	}
	var rows []row
	switch a.page {
	case pageEpisodes:
		a.watcher.See(func(s *watch.State) { a.rows = append([]diagnose.Episode(nil), s.History.Episodes...) })
		for _, e := range a.rows {
			rows = append(rows, row{a.text.Episode(e), view.DegreeOf(e.Verdict), true})
		}
	case pageValues:
		var values [][]string
		if a.selection != nil {
			values = a.text.Facts(a.selection.Verdict)
		} else {
			a.watcher.See(func(s *watch.State) {
				if !s.Last.Time.IsZero() {
					values = a.text.Values(s.Last)
				}
			})
		}
		for _, v := range values {
			rows = append(rows, row{cells: v})
		}
	case pageEvents:
		a.mu.Lock()
		for _, n := range a.notes {
			sign := view.Noticeable
			if n.Serious {
				sign = view.Severe
			}
			rows = append(rows, row{a.text.Note(n), sign, true})
		}
		a.mu.Unlock()
	}

	a.filling = true
	defer func() { a.filling = false }()
	count := int(user("SendMessageW", a.list, 0x1004, 0, 0))
	user("SendMessageW", a.list, 0xB, 0, 0)
	for ; count > len(rows); count-- {
		user("SendMessageW", a.list, 0x1008, uintptr(count-1), 0)
	}
	for i, r := range rows {
		image := int32(-2) // none
		if r.signs {
			image = int32(r.sign)
		}
		item := listItem{mask: 1 | 2, item: int32(i), text: wide(r.cells[0]), image: image}
		if i < count {
			user("SendMessageW", a.list, 0x104C, 0, ptr(&item))
		} else {
			user("SendMessageW", a.list, 0x104D, 0, ptr(&item))
		}
		for sub, cell := range r.cells[1:] {
			item := listItem{sub: int32(sub + 1), text: wide(cell)}
			user("SendMessageW", a.list, 0x1074, uintptr(i), ptr(&item))
		}
	}
	if a.page == pageEpisodes {
		a.mark()
	}
	user("SendMessageW", a.list, 0xB, 1, 0)
	user("InvalidateRect", a.list, 0, 0)
}

// mark selects the row of the chosen episode, which moves down when new ones arrive.
func (a *app) mark() {
	const selected = 2 | 1
	for i, e := range a.rows {
		on := uint32(0)
		if a.selection != nil && e.From.Equal(a.selection.From) {
			on = selected
		}
		item := listItem{stateMask: selected, state: on}
		user("SendMessageW", a.list, 0x102B, uintptr(i), ptr(&item))
	}
}
