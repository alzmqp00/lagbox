package view

import (
	"math/rand/v2"
	"slices"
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
	var loaded, grown History
	loaded.Load(all)
	grown.Load(all[:50])
	for i, s := range all[50:] {
		if grown.Add(s); i%4 == 0 {
			grown.Examine()
		}
	}
	grown.Examine()
	for name, h := range map[string]History{"loaded": loaded, "grown": grown} {
		if len(h.Points) != len(all) || len(h.Episodes) != 3 || len(h.tail) > 400 {
			t.Fatalf("%s: %d points, %d in the tail, %+v", name, len(h.Points), len(h.tail), h.Episodes)
		}
		for i, e := range h.Episodes {
			if e.Verdict.Culprit != "Chrome" || i > 0 && e.From.After(h.Episodes[i-1].From) {
				t.Errorf("%s: %+v", name, e)
			}
		}
	}
}

func TestTheWindowForgetsAfterADay(t *testing.T) {
	var h History
	for i := range 26 * 720 {
		s := calm(i)
		if i > 100 && i < 130 {
			s = busy(i)
		}
		h.Add(s)
		if i%100 == 0 {
			h.Examine()
		}
	}
	h.Examine()
	if span := h.Points[len(h.Points)-1].At.Sub(h.Points[0].At); span > 25*time.Hour+time.Minute || len(h.Episodes) != 0 {
		t.Errorf("%v, %+v", span, h.Episodes)
	}
}

func TestColumns(t *testing.T) {
	points := []Point{{noon, 0.2, 0.5, -1}, {noon.Add(5 * time.Second), 0.4, 0.5, -1}, {noon.Add(10 * time.Second), 1.5, 0.5, -1}, {noon.Add(80 * time.Second), 0.8, 0.5, 0.1}}
	got := Columns(points, noon, noon.Add(100*time.Second), 100)
	if !got[3].Known || got[3].CPU != 0.2 || got[10].CPU != 1 || got[10].Disk != -1 {
		t.Errorf("%+v", got[:11])
	}
	if got[50].Known || !got[80].Known || got[99].Known {
		t.Error("a hole in the record has to stay empty")
	}
	// Many points in one column give their mean.
	if got := Columns(points, noon, noon.Add(1000*time.Second), 10); got[0].CPU < 0.59 || got[0].CPU > 0.61 {
		t.Errorf("%+v", got[0])
	}
	if got := Columns(nil, noon, noon, 5); len(got) != 5 || got[0].Known {
		t.Errorf("%+v", got)
	}
}

func TestTicksAreRoundTimes(t *testing.T) {
	for _, minutes := range Spans {
		got := Ticks(noon.Add(-time.Duration(minutes)*time.Minute+7*time.Second), noon)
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

func TestReportAndValues(t *testing.T) {
	s := busy(1)
	s.Power, s.CommitLimit, s.SystemFree, s.SystemSize = &sample.Power{Watts: 45, Heat: 93, Limit: 0.7}, 20<<30, 100<<30, 400<<30
	v := diagnose.Explain([]sample.Snapshot{s, s, s}, "Windows")[0]
	var h History
	for i := range 40 {
		h.Add(busy(i))
	}
	h.Examine()
	for _, asked := range []string{"en", "zh-TW"} {
		l, _ := speak.Choose(asked)
		tx := Text{l}
		got := tx.Report(v, "now", s, h.Episodes, "test")
		for _, want := range []string{"Chrome", "45.0 W", "93 °C", "70%", "100 GB / 400 GB", l.Sentence(v.Headline)} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q is missing in\n%s", asked, want, got)
			}
		}
	}
}

func TestDegrees(t *testing.T) {
	for _, c := range []struct {
		v    diagnose.Verdict
		want Degree
	}{
		{diagnose.Verdict{Cause: diagnose.NoReason}, Fine},
		{diagnose.Verdict{Cause: diagnose.OneCore}, Fine},
		{diagnose.Verdict{Cause: diagnose.Program, Mild: true}, Slight},
		{diagnose.Verdict{Cause: diagnose.Memory, Mild: true}, Slight},
		{diagnose.Verdict{Cause: diagnose.Frozen}, Noticeable},
		{diagnose.Verdict{Cause: diagnose.Program, Weight: 1.96}, Noticeable},
		{diagnose.Verdict{Cause: diagnose.Disk, Weight: 1.3}, Noticeable},
		{diagnose.Verdict{Cause: diagnose.Disk, Weight: 2}, Severe},
		{diagnose.Verdict{Cause: diagnose.Memory, Weight: 2.5}, Severe},
		{diagnose.Verdict{Cause: diagnose.Failing}, Severe},
	} {
		if got := DegreeOf(c.v); got != c.want {
			t.Errorf("%+v is %d, want %d", c.v, got, c.want)
		}
	}
}

func TestNumbersOfAnEvent(t *testing.T) {
	var h History
	if h.Span() != Spans[0] || h.Mean(noon, noon.Add(time.Minute)).Known {
		t.Error("an empty record")
	}
	for i := range 200 {
		s := calm(i)
		if i >= 100 && i < 110 {
			s = busy(i)
		}
		h.Add(s)
	}
	at := func(i int) time.Time { return noon.Add(time.Duration(i) * 5 * time.Second) }
	if got := h.Mean(at(100), at(109)); !got.Known || got.CPU < 0.99 || got.Memory != 0.5 {
		t.Errorf("%+v", got)
	}
	if got := h.Mean(at(10), at(19)); got.CPU > 0.11 {
		t.Errorf("%+v", got)
	}
	if h.Span() != Spans[1] { // a quarter of an hour
		t.Error("still shows only the last minutes")
	}
}

// The window looks at the end of the record again and again, and lagbox back at all of it at
// once. Both have to say the same.
func TestPiecesSayTheSameAsTheWhole(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	names := []string{"a", "b", "c"}
	for round := range 12 {
		var record []sample.Snapshot
		kind, name, until := 0, "a", 0
		for i := range 12 * 60 * 3 { // three hours
			if i >= until {
				kind, name, until = r.IntN(5), names[r.IntN(3)], i+4+r.IntN(90)
			}
			s := sample.Snapshot{Time: noon.Add(time.Duration(i) * 5 * time.Second), Cores: 8, CPU: 0.1, MemTotal: 16 << 30, MemFree: 8 << 30, DiskBusy: 0.01, DiskDelay: time.Millisecond,
				Programs: []sample.Program{{Name: name, CPU: 0.2, Memory: 1 << 30}}}
			switch kind {
			case 1, 2:
				s.CPU, s.Slower, s.Programs[0].CPU = 1, 3, 7.7
			case 3:
				s.DiskBusy, s.DiskDelay = 1, 90*time.Millisecond
			}
			record = append(record, s)
		}
		var h History
		first := len(record) / 3
		h.Load(record[:first])
		for i, s := range record[first:] {
			if h.Add(s); i%4 == 0 {
				h.Examine()
			}
		}
		h.Examine()
		whole := diagnose.Join(diagnose.Episodes(record, sample.System))
		if len(whole) != len(h.Episodes) {
			for _, e := range whole {
				t.Logf("whole  %s %s %s", e.From.Format("15:04:05"), e.To.Format("15:04:05"), e.Verdict.Headline)
			}
			for _, e := range h.Episodes {
				t.Logf("window %s %s %s", e.From.Format("15:04:05"), e.To.Format("15:04:05"), e.Verdict.Headline)
			}
			t.Fatalf("round %d: %d events in the window, %d in the whole record", round, len(h.Episodes), len(whole))
		}
		slices.Reverse(whole)
		for i, e := range whole {
			if o := h.Episodes[i]; !o.From.Equal(e.From) || !o.To.Equal(e.To) || o.Verdict.Headline != e.Verdict.Headline {
				t.Fatalf("round %d: %v %v %q, but %v %v %q in the whole record", round, o.From, o.To, o.Verdict.Headline, e.From, e.To, e.Verdict.Headline)
			}
		}
	}
}
