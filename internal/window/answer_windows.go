package window

import (
	"github.com/alzmqp00/lagbox/internal/view"
)

// shown is the answer at the top: about an event that somebody has chosen, or about now.
func (a *app) shown() view.Answer {
	if a.selection != nil {
		return a.text.About(*a.selection)
	}
	if a.checking {
		return a.text.Current(nil, a.checked)
	}
	if a.current == nil && a.failed != nil {
		return a.text.Failed(a.failed)
	}
	return a.text.Current(a.current, a.checked)
}

// The answer is made of ordinary text controls, so that a screen reader can read it.
const (
	partWhen = iota
	partHeadline
	partBecause
	partAdvice
	partAlso
)

func (a *app) fontOf(part int) uintptr {
	switch part {
	case partWhen:
		return a.fontSmall
	case partHeadline:
		return a.fontHead
	}
	return a.fontBody
}

// answer writes the texts at the top, puts them in their place and returns where they end.
func (a *app) answer(width int) (bottom int) {
	shown := a.shown()
	a.sign = shown.Degree
	texts := [len(a.words)]string{shown.When, shown.Headline, shown.Because, shown.Advice, shown.Also}
	dc := user("GetDC", a.window)
	defer user("ReleaseDC", a.window, dc)
	left, y := a.px(16+32+14), a.px(14)
	room := max(width-left-a.px(16+buttonWidth+16), 50) // the buttons are to the right
	for i, s := range texts {
		high := 0
		if s != "" {
			high = a.write(dc, a.fontOf(i), 0, s, rect{0, 0, int32(room), 1000}, wrapped|measure)
		}
		if s != a.said[i] {
			a.said[i] = s
			user("SetWindowTextW", a.words[i], ptr(wide(s)))
		}
		user("MoveWindow", a.words[i], left, y, room, high, 1)
		if s != "" {
			y += high + a.px([...]int{1, 7, 5, 5, 5}[i])
		}
	}
	// Most answers need two lines below the headline. Keeping that room for shorter ones
	// stops everything below from jumping.
	return max(y+a.px(5), a.px(118))
}
