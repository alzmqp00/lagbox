package diagnose

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"lagbox/internal/sample"
)

const gb = 1 << 30

// calm is a healthy computer; each test breaks one thing.
func calm() sample.Snapshot {
	return sample.Snapshot{
		Cores: 8, CPU: 0.12, Speed: 1.1, MemTotal: 16 * gb, MemFree: 7 * gb, Commit: 0.5, PageIns: 3,
		DiskBusy: 0.04, DiskDelay: 300 * time.Microsecond,
		Programs: []sample.Program{
			{Name: "Chrome", Processes: 31, CPU: 0.3, Peak: 0.1, Memory: 3 * gb, IO: 2e5},
			{Name: "Code", Processes: 9, CPU: 0.2, Peak: 0.1, Memory: gb, IO: 1e5},
		},
	}
}

func with(changes ...func(*sample.Snapshot)) []sample.Snapshot {
	s := calm()
	for _, change := range changes {
		change(&s)
	}
	return []sample.Snapshot{s, s, s}
}

func TestVerdicts(t *testing.T) {
	for _, c := range []struct {
		name    string
		change  func(*sample.Snapshot)
		cause   Cause
		culprit string
	}{
		{"healthy", func(*sample.Snapshot) {}, NoReason, ""},
		{"model server fills the memory", func(s *sample.Snapshot) {
			s.MemFree, s.Commit, s.PageIns = gb/5, 0.98, 2400
			s.Programs = append(s.Programs, sample.Program{Name: "llama-server", Processes: 1, CPU: 3, Peak: 3, Memory: 8 * gb})
		}, Memory, "llama-server"},
		{"full memory keeps the disk busy too", func(s *sample.Snapshot) {
			s.MemFree, s.PageIns, s.DiskBusy, s.DiskDelay = gb/4, 3000, 1, 90*time.Millisecond
			s.Programs[0].Memory = 9 * gb
		}, Memory, "Chrome"},
		{"full memory without paging is only caching", func(s *sample.Snapshot) { s.MemFree = gb }, NoReason, ""},
		{"memory spread over many programs", func(s *sample.Snapshot) {
			s.MemFree, s.PageIns = gb/3, 900
			s.Programs[0].Memory = 2 * gb
		}, Memory, ""},
		{"one program takes everything", func(s *sample.Snapshot) {
			s.CPU = 0.97
			s.Programs = append(s.Programs, sample.Program{Name: "ffmpeg", CPU: 7.2, Peak: 7.2, Memory: gb})
		}, Program, "ffmpeg"},
		{"many programs together", func(s *sample.Snapshot) {
			s.CPU = 0.95
			s.Programs = []sample.Program{{Name: "a", CPU: 2.5, Peak: 2}, {Name: "b", CPU: 2.4, Peak: 2}, {Name: "c", CPU: 2.3, Peak: 2}}
		}, Crowd, ""},
		{"disk with a clear culprit", func(s *sample.Snapshot) {
			s.DiskBusy, s.DiskDelay = 0.99, 80*time.Millisecond
			s.Programs[1].IO = 9e7
		}, Disk, "Code"},
		{"disk without a culprit", func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 0.99, 80*time.Millisecond }, Disk, ""},
		{"busy but quick disk", func(s *sample.Snapshot) { s.DiskBusy = 0.99 }, Busy, ""},
		{"hot laptop", func(s *sample.Snapshot) { s.CPU, s.Speed = 0.7, 0.35 }, Slowed, ""},
		{"idle laptop runs slowly on purpose", func(s *sample.Snapshot) { s.CPU, s.Speed = 0.05, 0.3 }, NoReason, ""},
		{"one full core", func(s *sample.Snapshot) { s.Programs[1].Peak, s.Programs[1].CPU = 0.99, 1.05 }, OneCore, "Code"},
		{"one full core next to a bigger program", func(s *sample.Snapshot) {
			s.CPU = 0.6
			s.Programs[1].Peak, s.Programs[1].CPU = 0.98, 0.98
			s.Programs = append(s.Programs, sample.Program{Name: "llama-server", CPU: 4, Peak: 4})
		}, OneCore, "Code"},
		{"unknown values do not count as problems", func(s *sample.Snapshot) {
			s.Speed, s.Commit, s.PageIns, s.DiskBusy, s.DiskDelay = -1, -1, -1, -1, -1
		}, NoReason, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := Explain(with(c.change), "Windows")[0]
			if v.Cause != c.cause || v.Culprit != c.culprit {
				t.Fatalf("got %s (%q), want %s (%q)\n%s %s", v.Cause, v.Culprit, c.cause, c.culprit, v.Headline, v.Because)
			}
			for _, text := range []string{v.Headline, v.Because, v.Advice} {
				if text == "" || strings.Contains(text, "%!") || !strings.HasSuffix(text, ".") {
					t.Errorf("not a finished sentence: %q", text)
				}
			}
		})
	}
}

func TestNoRecordIsNotAVerdict(t *testing.T) {
	if v := Explain(nil, "Windows"); len(v) != 1 || v[0].Cause != NoReason || !strings.Contains(v[0].Advice, "record") {
		t.Fatalf("%+v", v)
	}
}

func TestAShortSpikeIsNotBlamed(t *testing.T) {
	quiet, spike := calm(), calm()
	spike.CPU = 1
	spike.Programs = append(spike.Programs, sample.Program{Name: "updater", CPU: 8, Peak: 1})
	if v := Explain([]sample.Snapshot{quiet, quiet, spike, quiet, quiet}, "Windows")[0]; v.Cause != NoReason {
		t.Fatalf("one busy moment became %s", v.Cause)
	}
}

func TestNumbersReadWell(t *testing.T) {
	for n, want := range map[uint64]string{0: "0 KB", 900 << 20: "900 MB", 3 << 29: "1.5 GB", 16 << 30: "16 GB"} {
		if got := Bytes(n); got != want {
			t.Errorf("Bytes(%d) = %q, want %q", n, got, want)
		}
	}
	if got := list([]string{"a", "b", "c"}); got != "a, b and c" {
		t.Error(got)
	}
}

func TestNobodyIsToldToCloseWindows(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay = 1, 70*time.Millisecond
		s.Programs = append(s.Programs, sample.Program{Name: "Windows antivirus", IO: 3e8})
	}), "Windows")[0]
	if v.Culprit != "Windows antivirus" || !strings.Contains(v.Advice, "do not close it") {
		t.Fatalf("%q: %s", v.Culprit, v.Advice)
	}
}

func TestNearlyFullMemoryIsMentioned(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.MemFree = 7 * gb / 5 }), "Windows")[0] // 9 % of 16 GB, no paging
	if v.Cause != NoReason || !strings.Contains(v.Headline, "running out") || !strings.Contains(v.Because, "Chrome") {
		t.Fatalf("%s %s", v.Headline, v.Because)
	}
}

var noon = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func record(minutes int, change func(minute int, s *sample.Snapshot)) []sample.Snapshot {
	var out []sample.Snapshot
	for i := range minutes * 12 {
		s := calm()
		s.Time = noon.Add(time.Duration(i) * 5 * time.Second)
		change(i/12, &s)
		out = append(out, s)
	}
	return out
}

func TestFindsTheLagThatIsOver(t *testing.T) {
	got := Episodes(record(30, func(m int, s *sample.Snapshot) {
		if m == 12 || m == 13 {
			s.MemFree, s.PageIns = gb/4, 2500
			s.Programs[0].Memory = 10 * gb
		}
		if m == 20 {
			s.DiskBusy, s.DiskDelay = 1, 60*time.Millisecond
			s.Programs[1].IO = 2e8
		}
	}), "Windows")
	if len(got) != 2 || got[0].Verdict.Culprit != "Chrome" || got[1].Verdict.Culprit != "Code" {
		t.Fatalf("%+v", got)
	}
	from, to := got[0].From.Sub(noon).Minutes(), got[0].To.Sub(noon).Minutes()
	if from < 11.5 || from > 12.5 || to < 13.5 || to > 14.5 {
		t.Fatalf("placed at minute %.1f to %.1f", from, to)
	}
}

func TestSleepIsNotAnEpisode(t *testing.T) {
	s := record(2, func(int, *sample.Snapshot) {})
	late := calm()
	late.Time, late.CPU = noon.Add(8*time.Hour), 1
	if got := Episodes(append(s, late), "Windows"); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestThePastIsToldInThePast(t *testing.T) {
	present := regexp.MustCompile(`\b(is|are|holds|has|keeps|gets|takes|looks|have|waits|cannot|can|runs)\b`)
	allowed := strings.NewReplacer("which is many times slower", "", "That is how a computer protects itself from heat or saves its battery", "")
	for _, change := range []func(*sample.Snapshot){
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Programs[0].Memory = gb/4, 2500, 10*gb },
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Programs = gb/4, 2500, nil },
		func(s *sample.Snapshot) { s.MemFree, s.Commit = gb/4, 0.99 },
		func(s *sample.Snapshot) { s.Late = 20 * time.Millisecond },
		func(s *sample.Snapshot) { s.Hung = []string{"Code"} },
		func(s *sample.Snapshot) { s.Worst = 300 * time.Millisecond },
		func(s *sample.Snapshot) { s.CPU, s.Programs[1].Peak, s.Programs[1].CPU = -1, 0.99, 1.05 },
		func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay, s.Programs[1].IO = 1, 60*time.Millisecond, 2e8 },
		func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 1, 60*time.Millisecond },
		func(s *sample.Snapshot) { s.CPU, s.Speed = 0.7, 0.35 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU = 0.97, 7 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU = 0.91, 4 },
		func(s *sample.Snapshot) { s.CPU = 0.97 },
		func(s *sample.Snapshot) { s.CPU, s.Programs = 0.97, nil },
		func(s *sample.Snapshot) { s.Programs[1].Peak, s.Programs[1].CPU = 0.99, 1.05 },
	} {
		v := inPast(Explain(with(change), "Windows")[0])
		for _, text := range []string{v.Headline, v.Because} {
			if word := present.FindString(allowed.Replace(text)); word != "" {
				t.Errorf("%q is in the present: %s", word, text)
			}
		}
	}
}

func TestTheEdgesOfALagAreNotAnotherLag(t *testing.T) {
	s := record(5, func(int, *sample.Snapshot) {})
	for i := 24; i < 30; i++ { // half a minute at full load, with a softer first and last step
		s[i].CPU, s[i].Programs[0].CPU = 1, 7
	}
	s[23].CPU, s[23].Programs[0].CPU, s[23].Programs[1].CPU = 1, 2, 2
	s[30].CPU, s[30].Programs[0].CPU, s[30].Programs[1].CPU = 1, 2, 2
	if got := Episodes(s, "Windows"); len(got) != 1 || got[0].Verdict.Culprit != "Chrome" || strings.Contains(got[0].Verdict.Advice, "again, if") {
		t.Fatalf("%+v", got)
	}
}

// blind is a system like macOS, which does not tell us everything.
func blind(s *sample.Snapshot) { s.CPU, s.Speed, s.DiskBusy, s.DiskDelay = -1, -1, -1, -1 }

func TestUnknownIsNotFine(t *testing.T) {
	v := Explain(with(blind), "macOS")[0]
	text := v.Headline + v.Because
	if v.Cause != NoReason || !strings.Contains(text, "the processor and the disk") || strings.Contains(text, "room to spare") {
		t.Errorf("%+v", v)
	}
	for _, f := range v.Facts {
		if strings.Contains(f.Value, "-") {
			t.Errorf("shows an unknown value: %+v", f)
		}
	}
}

func TestSeesABusyProcessorWithoutTheTotal(t *testing.T) {
	v := Explain(with(blind, func(s *sample.Snapshot) { s.Programs[0].CPU = 0.95 * float64(s.Cores) }), "macOS")[0]
	if v.Cause != Program || v.Culprit != "Chrome" || !strings.HasPrefix(v.Facts[0].Value, "at least") {
		t.Errorf("%+v", v)
	}
}

func TestDoesNotBlameTheDiskWithoutProof(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.MemFree, s.Commit, s.PageIns = gb/4, 0.99, 0 }), "Linux")[0]
	if v.Cause != Memory || strings.Contains(v.Because, "disk") {
		t.Errorf("%+v", v)
	}
}

// Found in a real record: seven of sixteen cores are not the whole processor.
func TestDoesNotExaggerate(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Cores, s.CPU, s.Programs[0].CPU = 16, 0.91, 7.4 }), "Windows")[0]
	if v.Culprit != "Chrome" || strings.Contains(v.Headline, "whole") {
		t.Errorf("%+v", v)
	}
}

func TestBusyIsNotSlow(t *testing.T) {
	full := func(late time.Duration) func(*sample.Snapshot) {
		return func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Late = 0.97, 7, late }
	}
	for late, want := range map[time.Duration]Cause{0: Program, 700 * time.Microsecond: Busy, 11 * time.Millisecond: Program} {
		if v := Explain(with(full(late)), "Windows")[0]; v.Cause != want {
			t.Errorf("waiting %v: %+v", late, v)
		}
	}
	calmly := record(3, func(m int, s *sample.Snapshot) { full(700 * time.Microsecond)(s) })
	if got := Episodes(calmly, "Windows"); len(got) != 0 {
		t.Errorf("reported something that nobody felt: %+v", got)
	}
}

func TestAdmitsAWaitWithoutACause(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Late = 20 * time.Millisecond }), "Windows")[0]
	if v.Cause != Unclear || !strings.Contains(v.Headline, "cannot see why") {
		t.Errorf("%+v", v)
	}
	slow := record(3, func(m int, s *sample.Snapshot) {
		if m == 1 {
			s.Late = 20 * time.Millisecond
		}
	})
	if got := Episodes(slow, "Windows"); len(got) != 1 || got[0].Verdict.Cause != Unclear {
		t.Errorf("a lag without a cause is missing from the history: %+v", got)
	}
}

func TestDoesNotBlameIdlePrograms(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.CPU, s.Programs[0].CPU, s.Programs[1].CPU = 0.97, 3.5, 3.5
		s.Programs = append(s.Programs, sample.Program{Name: "Windows itself", CPU: 0.02})
	}), "Windows")[0]
	if v.Cause != Crowd || strings.Contains(v.Because, "Windows") {
		t.Errorf("%+v", v)
	}
}

// Found in a real record: a large model was loaded, then a browser was opened.
func TestLoadingAProgramIsNotAMemoryProblem(t *testing.T) {
	loading := record(3, func(m int, s *sample.Snapshot) {
		s.MemFree, s.Commit, s.PageIns, s.DiskBusy, s.Late = 27*gb/10, 0.96, 21812, 0.06, 400*time.Microsecond
	})
	if got := Episodes(loading, "Windows"); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	if v := Explain(loading, "Windows")[0]; v.Cause != NoReason {
		t.Errorf("%+v", v)
	}
}

func TestGraphicsCard(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.GPU, s.Programs[0].GPU = 0.98, 0.9 }), "Windows")[0]
	if v.Cause != Graphics || v.Culprit != "Chrome" {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(func(s *sample.Snapshot) { s.GPU = -1 }), "Linux")[0]; !strings.Contains(v.Advice, "graphics card") {
		t.Errorf("does not admit that it cannot see the card: %+v", v)
	}
	playing := record(3, func(m int, s *sample.Snapshot) { s.GPU, s.Programs[0].GPU = 0.99, 0.95 })
	if got := Episodes(playing, "Windows"); len(got) != 0 {
		t.Errorf("an evening of games is not a lag: %+v", got)
	}
}

func TestAWindowThatDoesNotRespond(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Hung = []string{"Code"} }), "Windows")[0]
	if v.Cause != Frozen || v.Culprit != "Code" {
		t.Errorf("%+v", v)
	}
	v = Explain(with(func(s *sample.Snapshot) {
		s.Hung, s.MemFree, s.PageIns = []string{"Code"}, gb/4, 2500
	}), "Windows")[0]
	if v.Cause != Memory || v.Facts[len(v.Facts)-1].Value != "not responding" {
		t.Errorf("a hung window hides the reason for it: %+v", v)
	}
	s := with(func(*sample.Snapshot) {})
	s[2].Hung = []string{"Code"}
	if v := Explain(s, "Windows")[0]; v.Cause == Frozen {
		t.Errorf("one reading of three is not enough: %+v", v)
	}
}

func TestAMomentOfStandstill(t *testing.T) {
	moment := record(5, func(m int, s *sample.Snapshot) { s.Worst = 14 * time.Millisecond })
	if got := Episodes(moment, "Windows"); len(got) != 0 {
		t.Errorf("normal use: %+v", got)
	}
	moment[30].Worst = 140 * time.Millisecond
	got := Episodes(moment, "Windows")
	if len(got) != 1 || got[0].Verdict.Cause != Stutter || got[0].To.Sub(got[0].From) > 5*time.Second {
		t.Errorf("%+v", got)
	}
	moment[30].Time = moment[30].Time.Add(8 * time.Hour)
	if got := Episodes(moment[:31], "Windows"); len(got) != 0 {
		t.Errorf("waking up is not a standstill: %+v", got)
	}
}

func TestABusyDiskThatAnswersIsNotSlow(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 1, 6*time.Millisecond }), "Windows")[0]
	if v.Cause != Busy || strings.Contains(v.Because, "room to spare") {
		t.Errorf("%+v", v)
	}
}

func TestSharedWorkIsNotStuckOnOneCore(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.CPU, s.Programs[0].CPU, s.Programs[0].Peak, s.Programs[0].Full = 0.5, 4, 1, 4
	}), "Windows")[0]
	if v.Cause != NoReason {
		t.Errorf("%+v", v)
	}
}
