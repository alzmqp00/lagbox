package window

import (
	"fmt"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/view"
)

// shown is the answer at the top, with a line above it that says what it is about.
func (a *app) shown() (when string, v diagnose.Verdict, sign view.Degree) {
	if e := a.selection; e != nil {
		return fmt.Sprintf(a.tr("%s, duration %s"), e.From.Local().Format("2006-01-02 15:04:05"), a.text.Lasting(e.To.Sub(e.From))), e.Verdict, view.DegreeOf(e.Verdict)
	}
	if a.checking || len(a.current) == 0 {
		return a.tr("Current state"), diagnose.Verdict{Headline: a.tr("Checking the computer..."), Because: a.tr("This takes about four seconds.")}, view.Fine
	}
	return fmt.Sprintf(a.tr("Current state, checked at %s"), a.checked.Format("15:04:05")), a.current[0], view.DegreeOf(a.current[0])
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
	when, v, sign := a.shown()
	a.sign = sign
	texts := [len(a.words)]string{when, a.text.Sentence(v.Headline), a.text.Sentence(v.Because), a.text.Sentence(v.Advice)}
	if a.selection == nil && !a.checking && len(a.current) > 1 {
		texts[partAlso] = fmt.Sprintf(a.tr("Also: %s"), a.text.Sentence(a.current[1].Headline))
	}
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
