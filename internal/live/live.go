// Package live shows in a terminal what the window shows on Windows: the answer, a graph
// of the last minutes or hours, and the list of what went wrong.
package live

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/look"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/term"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

// Run shows the live view until somebody leaves it. It records meanwhile.
func Run(folder string, text view.Text, colour bool) error {
	screen, err := term.Open()
	if err != nil {
		return errors.New(text.Words("This command needs a terminal."))
	}
	defer screen.Close()

	news := make(chan bool, 1)
	l := &live{text: text, colour: colour, blocks: term.Blocks()}
	l.watcher = watch.Start(folder, func() {
		select {
		case news <- true:
		default: // it knows already
		}
	})
	defer l.watcher.Stop()

	type result struct {
		verdicts []diagnose.Verdict
		last     sample.Snapshot
		failed   error
	}
	checked := make(chan result, 1)
	check := func() {
		if l.checking {
			return
		}
		l.checking, l.chosen = true, nil
		go func() {
			verdicts, seen, err := look.Now(folder, 3)
			var last sample.Snapshot
			if err == nil {
				last = seen[len(seen)-1]
			}
			checked <- result{verdicts, last, err}
		}()
	}
	check()
	type log struct {
		notes  []notes.Note
		failed bool
	}
	noted, asked := make(chan log, 1), false
	ask := func() {
		if asked || time.Since(l.notesRead) < time.Minute {
			return
		}
		asked = true
		go func() {
			found, err := notes.Since(time.Now().Add(-90 * 24 * time.Hour))
			noted <- log{found, err != nil}
		}()
	}
	ask()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	size := time.NewTicker(400 * time.Millisecond) // no system tells all of us when the size changes
	defer size.Stop()

	columns, lines := screen.Size()
	for {
		screen.Show(l.frame(columns, lines, time.Now()))
		select {
		case key, ok := <-screen.Keys():
			if !ok {
				return nil // the terminal is gone
			}
			switch l.press(key) {
			case leave:
				return nil
			case examine:
				check()
			}
			if l.page == windowsEvents {
				ask() // something may have been added since
			}
		case <-news:
		case r := <-checked:
			l.checking, l.failed = false, r.failed
			if r.verdicts != nil {
				l.current, l.checked = r.verdicts, time.Now()
				l.watcher.See(func(s *watch.State) { s.Last = r.last })
			}
		case n := <-noted:
			asked, l.notes, l.notesRead, l.notesFailed = false, n.notes, time.Now(), n.failed
		case <-size.C:
			if c, n := screen.Size(); c != columns || n != lines {
				columns, lines = c, n
				screen.Forget()
			}
		case <-stop:
			return nil
		}
	}
}

// The pages below the graph.
const (
	events = iota
	measurements
	windowsEvents
	pages
)

type live struct {
	text           view.Text
	watcher        *watch.Watcher
	colour, blocks bool

	page        int
	period      int               // index of view.Spans, plus one; 0 lets it choose
	chosen      *diagnose.Episode // an event of the past instead of the current state
	first       int               // the first line of the page that is shown
	room        int               // how many lines of the page were shown last time
	current     []diagnose.Verdict
	checked     time.Time
	checking    bool
	failed      error // why there is no answer yet
	notes       []notes.Note
	notesRead   time.Time
	notesFailed bool
}

// what a key asks for beyond a change of the picture.
const (
	nothing = iota
	leave
	examine
)

func (l *live) press(key string) int {
	switch key {
	case "q", "Q", "ctrl+c":
		return leave
	case "esc":
		l.chosen, l.first = nil, 0
	case "enter", "space":
		return examine
	case "tab", "right":
		l.page, l.first = (l.page+1)%l.pages(), 0
	case "backtab", "left":
		l.page, l.first = (l.page+l.pages()-1)%l.pages(), 0
	case "p", "P":
		l.period = (l.span()+1)%len(view.Spans) + 1
	case "up", "k":
		l.move(-1)
	case "down", "j":
		l.move(1)
	case "pgup":
		l.move(-max(l.room-1, 1))
	case "pgdn":
		l.move(max(l.room-1, 1))
	case "home":
		l.move(-1 << 20)
	case "end":
		l.move(1 << 20)
	}
	return nothing
}

// pages is how many there are: only Windows has a log that we can read.
func (l *live) pages() int {
	if sample.System == "Windows" {
		return pages
	}
	return pages - 1
}

// move chooses another event, or scrolls where there is nothing to choose.
func (l *live) move(by int) {
	if l.page != events {
		l.first = max(l.first+by, 0) // the frame knows where the end is
		return
	}
	l.watcher.See(func(s *watch.State) {
		all := s.History.Episodes
		if len(all) == 0 {
			return
		}
		at := -1
		for i := range all {
			if all[i].Is(l.chosen) {
				at = i
			}
		}
		if at < 0 && by < 0 {
			return
		}
		e := all[min(max(at+by, 0), len(all)-1)]
		l.chosen = &e
	})
}

func (l *live) span() int {
	if l.period > 0 {
		return l.period - 1
	}
	chosen := view.Spans[0]
	l.watcher.See(func(s *watch.State) { chosen = s.History.Span() })
	for i, minutes := range view.Spans {
		if minutes == chosen {
			return i
		}
	}
	return 0
}

func (l *live) answer() view.Answer {
	switch {
	case l.chosen != nil:
		return l.text.About(*l.chosen)
	case l.checking:
		return l.text.Current(nil, l.checked)
	case l.current == nil && l.failed != nil:
		return l.text.Failed(l.failed)
	}
	return l.text.Current(l.current, l.checked)
}

func (l *live) periodName(minutes int) string {
	switch {
	case minutes < 60:
		return fmt.Sprintf(l.text.Words("Last %d minutes"), minutes)
	case minutes == 60:
		return l.text.Words("Last hour")
	}
	return fmt.Sprintf(l.text.Words("Last %d hours"), minutes/60)
}
