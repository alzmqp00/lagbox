package live

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/example"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/term"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

var codes = regexp.MustCompile(`\x1b\[\d+m`)

// start returns a view of the example, or of an empty record.
func start(t *testing.T, folder string) *live {
	t.Helper()
	ready := make(chan bool, 100)
	l := &live{text: view.Text{}, colour: true, blocks: true, watcher: watch.Start(folder, func() { ready <- true })}
	t.Cleanup(l.watcher.Stop)
	<-ready
	l.current, l.checked = diagnose.Explain(nil, "Windows"), time.Now()
	l.notes = []notes.Note{{Time: time.Now(), Count: 3, Text: "The graphics driver stopped working and was restarted."}}
	return l
}

func TestEveryFrameFits(t *testing.T) {
	folder := t.TempDir()
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	full, empty := start(t, folder), start(t, t.TempDir())
	for name, l := range map[string]*live{"a day": full, "nothing yet": empty} {
		for _, tag := range speak.Languages() {
			language, err := speak.Choose(tag.Tag)
			if err != nil {
				t.Fatal(err)
			}
			l.text = view.Text{Language: language}
			for _, size := range [][2]int{{60, 18}, {80, 24}, {100, 30}, {132, 43}, {240, 70}} {
				for _, keys := range []string{"", "down", "down down down", "tab", "tab tab", "p", "p p", "end", "esc"} {
					l.chosen, l.page, l.period, l.first = nil, 0, 0, 0
					for _, k := range strings.Fields(keys) {
						l.press(k)
					}
					frame := l.frame(size[0], size[1], time.Now())
					if len(frame) != size[1] {
						t.Fatalf("%s, %s, %v, %q: %d lines", name, tag.Tag, size, keys, len(frame))
					}
					for i, line := range frame {
						if n := term.Width(codes.ReplaceAllString(line, "")); n > size[0] {
							t.Errorf("%s, %s, %v, %q: line %d takes %d columns: %q", name, tag.Tag, size, keys, i, n, line)
						}
					}
				}
			}
		}
	}
	// No name of a line or of a period may be cut.
	for _, tag := range speak.Languages() {
		language, _ := speak.Choose(tag.Tag)
		full.text, full.chosen, full.page = view.Text{Language: language}, nil, 0
		screen := codes.ReplaceAllString(strings.Join(full.frame(100, 30, time.Now()), "\n"), "")
		for _, name := range []string{language.Words("Processor"), language.Words("Memory"), language.Words("Disk"), full.periodName(view.Spans[full.span()])} {
			if !strings.Contains(screen, name+" ") {
				t.Errorf("%s: %q is cut", tag.Tag, name)
			}
		}
	}
	if got := full.frame(40, 10, time.Now()); len(got) != 1 || !strings.Contains(got[0], "small") && got[0] == "" {
		t.Errorf("%q", got)
	}
}

func TestChoosingAnEvent(t *testing.T) {
	folder := t.TempDir()
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	l := start(t, folder)
	if l.press("up"); l.chosen != nil {
		t.Error("up from the current state")
	}
	l.press("down")
	l.press("down")
	l.press("down")
	if l.chosen == nil || l.chosen.Verdict.Culprit != "Node.js" {
		t.Fatalf("the third event is %+v", l.chosen)
	}
	screen := codes.ReplaceAllString(strings.Join(l.frame(100, 30, time.Now()), "\n"), "")
	for _, want := range []string{"Your computer was out of memory.", "Node.js needed 14 GB", "91%", "█"} {
		if !strings.Contains(screen, want) {
			t.Errorf("%q is missing in\n%s", want, screen)
		}
	}
	l.press("tab")
	if screen := strings.Join(l.frame(100, 30, time.Now()), "\n"); !strings.Contains(screen, "moved to and from disk") {
		t.Errorf("the numbers of the event are missing in\n%s", screen)
	}
	l.press("backtab")
	l.press("end")
	last := l.chosen
	if l.press("down"); !l.chosen.From.Equal(last.From) {
		t.Error("goes past the end")
	}
	if l.press("esc"); l.chosen != nil {
		t.Error("esc does not go back")
	}
	if l.press("q") != leave || l.press("enter") != examine || l.press("ctrl+c") != leave || l.press("x") != nothing {
		t.Error("keys")
	}
}

// Found by a reviewer: in a terminal of the usual size the list said "Your computer was out...".
func TestTheSmallestTerminal(t *testing.T) {
	folder := t.TempDir()
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	l := start(t, folder)
	l.press("down")
	l.press("down")
	l.press("down")
	for _, tag := range speak.Languages() {
		language, _ := speak.Choose(tag.Tag)
		l.text = view.Text{Language: language}
		if screen := l.frame(leastColumns, leastLines, time.Now()); strings.Count(strings.Join(screen, "\n"), "●") < 2 {
			t.Errorf("%s:\n%s", tag.Tag, strings.Join(screen, "\n"))
		}
	}
}

func TestTheListCanBeReadInASmallTerminal(t *testing.T) {
	folder := t.TempDir()
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	l := start(t, folder)
	for _, columns := range []int{60, 72, 80, 100, 160} {
		screen := strings.Join(l.frame(columns, 32, time.Now()), "\n")
		if !strings.Contains(screen, "Your computer was out of") || columns >= 72 && !strings.Contains(screen, "Your computer was out of memory.") {
			t.Errorf("%d columns:\n%s", columns, screen)
		}
	}
}

func TestWithoutColoursAndBlocks(t *testing.T) {
	folder := t.TempDir()
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	l := start(t, folder)
	l.colour, l.blocks = false, false
	l.press("down")
	frame := strings.Join(l.frame(80, 24, time.Now()), "\n")
	if codes := codes.FindAllString(strings.NewReplacer("\x1b[7m", "", "\x1b[0m", "").Replace(frame), -1); len(codes) > 0 {
		t.Errorf("colours: %q", codes)
	}
	for _, r := range frame {
		if r > 0x7e && r != '\u2013' && r != '\u2026' {
			t.Errorf("%q cannot be shown everywhere", r)
			break
		}
	}
}

// Show prints a frame, to look at it: LAGBOX_FRAME=zh-TW go test -run Show -v ./internal/live
func TestShow(t *testing.T) {
	tag := os.Getenv("LAGBOX_FRAME")
	if tag == "" {
		t.Skip()
	}
	folder := t.TempDir()
	example.WriteDay(folder)
	l := start(t, folder)
	language, _ := speak.Choose(tag)
	l.text = view.Text{Language: language}
	for _, keys := range []string{"", "down down down", "down down down tab"} {
		l.chosen, l.page = nil, 0
		for _, k := range strings.Fields(keys) {
			l.press(k)
		}
		os.Stdout.WriteString(strings.Join(l.frame(100, 32, time.Now()), "\n") + "\n" + strings.Repeat("-", 100) + "\n")
	}
}
