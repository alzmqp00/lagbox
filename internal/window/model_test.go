package window

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/speak"
)

var noon = time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)

// calm is a quiet moment, i intervals after noon.
func calm(i int) sample.Snapshot {
	return sample.Snapshot{
		Time: noon.Add(time.Duration(i) * 5 * time.Second), Cores: 8, CPU: 0.1, Speed: 1, MemTotal: 16 << 30, MemFree: 8 << 30, Commit: 0.5, PageIns: 1, DiskBusy: 0.02, DiskDelay: time.Millisecond, GPU: 0.1,
		Programs: []sample.Program{{Name: "Chrome", CPU: 0.4, Memory: 3 << 30}},
	}
}

func busy(i int) sample.Snapshot {
	s := calm(i)
	s.CPU, s.Slower, s.Programs[0].CPU = 1, 4, 7.6
	return s
}

func TestHistoryIsTheSameHoweverItArrives(t *testing.T) {
	var all []sample.Snapshot
	for i := range 1200 { // 100 minutes with three lags, one of them across the edge of the tail
		s := calm(i)
		if i > 300 && i < 330 || i > 1010 && i < 1035 || i > 1150 && i < 1165 {
			s = busy(i)
		}
		all = append(all, s)
	}
	var loaded, grown history
	loaded.load(all)
	grown.load(all[:50])
	for i, s := range all[50:] {
		if grown.add(s); i%4 == 0 {
			grown.examine()
		}
	}
	grown.examine()
	for name, h := range map[string]history{"loaded": loaded, "grown": grown} {
		if len(h.points) != len(all) || len(h.episodes) != 3 || len(h.tail) > 400 {
			t.Fatalf("%s: %d points, %d in the tail, %+v", name, len(h.points), len(h.tail), h.episodes)
		}
		for i, e := range h.episodes {
			if e.Verdict.Culprit != "Chrome" || i > 0 && e.From.After(h.episodes[i-1].From) {
				t.Errorf("%s: %+v", name, e)
			}
		}
	}
}

func TestTheWindowForgetsAfterADay(t *testing.T) {
	var h history
	for i := range 26 * 720 {
		s := calm(i)
		if i > 100 && i < 130 {
			s = busy(i)
		}
		h.add(s)
		if i%100 == 0 {
			h.examine()
		}
	}
	h.examine()
	if span := h.points[len(h.points)-1].at.Sub(h.points[0].at); span > 25*time.Hour+time.Minute || len(h.episodes) != 0 {
		t.Errorf("%v, %+v", span, h.episodes)
	}
}

func TestColumns(t *testing.T) {
	points := []point{{noon, 0.2, 0.5, -1}, {noon.Add(5 * time.Second), 0.4, 0.5, -1}, {noon.Add(10 * time.Second), 1.5, 0.5, -1}, {noon.Add(80 * time.Second), 0.8, 0.5, 0.1}}
	got := columns(points, noon, noon.Add(100*time.Second), 100)
	if !got[3].known || got[3].cpu != 0.2 || got[10].cpu != 1 || got[10].disk != -1 {
		t.Errorf("%+v", got[:11])
	}
	if got[50].known || !got[80].known || got[99].known {
		t.Error("a hole in the record has to stay empty")
	}
	// Many points in one column give their mean.
	if got := columns(points, noon, noon.Add(1000*time.Second), 10); got[0].cpu < 0.59 || got[0].cpu > 0.61 {
		t.Errorf("%+v", got[0])
	}
	if got := columns(nil, noon, noon, 5); len(got) != 5 || got[0].known {
		t.Errorf("%+v", got)
	}
}

func TestTicksAreRoundTimes(t *testing.T) {
	for _, minutes := range spans {
		got := ticks(noon.Add(-time.Duration(minutes)*time.Minute+7*time.Second), noon)
		if len(got) < 4 || len(got) > 8 {
			t.Errorf("%d minutes have %d marks", minutes, len(got))
		}
		for _, at := range got {
			if at.Second() != 0 || minutes > 60 && at.Minute() != 0 {
				t.Errorf("%v", at)
			}
		}
	}
}

// Everything that the window says needs a translation.
func TestTheWindowIsTranslated(t *testing.T) {
	chinese, err := speak.Choose("zh-TW")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, name := range []string{"model.go", "window_windows.go"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		code.Write(b)
	}
	found := 0
	check := func(english string) {
		if found++; chinese.Words(english) == english {
			t.Errorf("no translation for %q", english)
		}
	}
	for _, m := range regexp.MustCompile("(?:a\\.tr|t\\.Words)\\((\"(?:[^\"\\\\]|\\\\.)*\")\\)").FindAllStringSubmatch(code.String(), -1) {
		var english string
		if _, err := fmt.Sscanf(m[1], "%q", &english); err != nil {
			t.Fatal(m[1], err)
		}
		check(english)
	}
	for _, m := range regexp.MustCompile(`(?m)^\s*(?:all = \[\]column)?\{+"([A-Z][^"]*)", (?:\d+|0x)|\{"([A-Z][^"]*)", \d+, (?:true|false)\}|\tadd\([^"]*"([^"]*)"`).FindAllStringSubmatch(code.String(), -1) {
		check(m[1] + m[2] + m[3])
	}
	if found < 70 {
		t.Errorf("found only %d texts", found)
	}
}

func TestReportAndValues(t *testing.T) {
	s := busy(1)
	s.Power, s.CommitLimit, s.SystemFree, s.SystemSize = &sample.Power{Watts: 45, Heat: 93, Limit: 0.7}, 20<<30, 100<<30, 400<<30
	v := diagnose.Explain([]sample.Snapshot{s, s, s}, "Windows")[0]
	var h history
	for i := range 40 {
		h.add(busy(i))
	}
	h.examine()
	for _, asked := range []string{"en", "zh-TW"} {
		l, _ := speak.Choose(asked)
		tx := text{l}
		got := tx.report(v, "now", s, h.episodes, "test")
		for _, want := range []string{"Chrome", "45.0 W", "93 °C", "70 %", "100 GB / 400 GB", l.Sentence(v.Headline)} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q is missing in\n%s", asked, want, got)
			}
		}
	}
}

func TestDegrees(t *testing.T) {
	for _, c := range []struct {
		v    diagnose.Verdict
		want degree
	}{
		{diagnose.Verdict{Cause: diagnose.NoReason}, fine},
		{diagnose.Verdict{Cause: diagnose.OneCore}, fine},
		{diagnose.Verdict{Cause: diagnose.Program, Mild: true}, slight},
		{diagnose.Verdict{Cause: diagnose.Memory, Mild: true}, slight},
		{diagnose.Verdict{Cause: diagnose.Frozen}, noticeable},
		{diagnose.Verdict{Cause: diagnose.Program, Weight: 1.96}, noticeable},
		{diagnose.Verdict{Cause: diagnose.Disk, Weight: 1.3}, noticeable},
		{diagnose.Verdict{Cause: diagnose.Disk, Weight: 2}, severe},
		{diagnose.Verdict{Cause: diagnose.Memory, Weight: 2.5}, severe},
		{diagnose.Verdict{Cause: diagnose.Failing}, severe},
	} {
		if got := degreeOf(c.v); got != c.want {
			t.Errorf("%+v is %d, want %d", c.v, got, c.want)
		}
	}
}

func TestNumbersOfAnEvent(t *testing.T) {
	var h history
	if h.span() != spans[0] || h.mean(noon, noon.Add(time.Minute)).known {
		t.Error("an empty record")
	}
	for i := range 200 {
		s := calm(i)
		if i >= 100 && i < 110 {
			s = busy(i)
		}
		h.add(s)
	}
	at := func(i int) time.Time { return noon.Add(time.Duration(i) * 5 * time.Second) }
	if got := h.mean(at(100), at(109)); !got.known || got.cpu < 0.99 || got.memory != 0.5 {
		t.Errorf("%+v", got)
	}
	if got := h.mean(at(10), at(19)); got.cpu > 0.11 {
		t.Errorf("%+v", got)
	}
	if h.span() != spans[1] { // a quarter of an hour
		t.Error("still shows only the last minutes")
	}
}
