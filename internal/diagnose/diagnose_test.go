package diagnose

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

const gb = 1 << 30

// calm is a healthy computer; each test breaks one thing.
func calm() sample.Snapshot {
	return sample.Snapshot{
		Cores: 8, CPU: 0.12, Speed: 1.1, MemTotal: 16 * gb, MemFree: 7 * gb, Commit: 0.5, PageIns: 3,
		DiskBusy: 0.04, DiskDelay: 300 * time.Microsecond, DiskWrite: 3e5,
		Programs: []sample.Program{
			{Name: "Chrome", Processes: 31, CPU: 0.3, Peak: 0.1, Memory: 3 * gb, Write: 2e5},
			{Name: "Code", Processes: 9, CPU: 0.2, Peak: 0.1, Memory: gb, Write: 1e5},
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
		{"full memory without paging is only a warning", func(s *sample.Snapshot) { s.MemFree = gb }, Memory, ""},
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
			s.Programs[1].Write, s.DiskWrite = 9e7, 1e8
		}, Disk, "Code"},
		{"disk without a culprit", func(s *sample.Snapshot) { s.DiskWrite = 5e7; s.DiskBusy, s.DiskDelay = 0.99, 80*time.Millisecond }, Disk, ""},
		{"busy but quick disk", func(s *sample.Snapshot) { s.DiskWrite = 5e7; s.DiskBusy = 0.99 }, Disk, ""},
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
		s.Programs = append(s.Programs, sample.Program{Name: "Windows antivirus", Read: 3e8})
		s.DiskRead = 3.1e8
	}), "Windows")[0]
	if v.Culprit != "Windows antivirus" || !strings.Contains(v.Advice, "Do not close it") {
		t.Fatalf("%q: %s", v.Culprit, v.Advice)
	}
}

func TestNearlyFullMemoryIsMentioned(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.MemFree = 7 * gb / 5 }), "Windows")[0] // 9 % of 16 GB, no paging
	if v.Cause != Memory || !v.Mild || !strings.Contains(v.Headline, "is low") || !strings.Contains(v.Because, "Chrome") {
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
			s.Programs[1].Write, s.DiskWrite = 2e8, 2.2e8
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

// slow is a processor with work to do that runs far below its speed.
func slow(p sample.Power) func(*sample.Snapshot) {
	return func(s *sample.Snapshot) { s.CPU, s.Speed, s.Power = 0.7, 0.5, &p }
}

func TestThePastIsToldInThePast(t *testing.T) {
	present := regexp.MustCompile(`\b(is|are|holds|wants|has|keeps|gets|get|need|needs|takes|looks|appears|have|waits|cannot|can|runs|answers|responds|limits)\b`)
	allowed := strings.NewReplacer("It is a hard disk with moving parts, which manages", "", "which is many times slower", "", "A computer does this to protect itself from heat or to save its battery", "", "you may hardly have noticed", "", "many computers save energy then", "", "This happens with network drives that are disconnected and with disks that are failing", "", "That is typical of an SSD whose fast part is full", "", "a hard disk with moving parts, which manages", "", "which the card reaches many times slower", "", "that this virtual machine runs on", "")
	for _, change := range []func(*sample.Snapshot){
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Programs[0].Memory = gb/4, 2500, 10*gb },
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Programs = gb/4, 2500, nil },
		func(s *sample.Snapshot) { s.MemFree, s.Commit = gb/4, 0.99 },
		func(s *sample.Snapshot) { s.Late = 20 * time.Millisecond },
		func(s *sample.Snapshot) { s.Hung = []string{"Code"} },
		func(s *sample.Snapshot) { s.Worst = 300 * time.Millisecond },
		func(s *sample.Snapshot) { s.CPU, s.Programs[1].Peak, s.Programs[1].CPU = -1, 0.99, 1.05 },
		func(s *sample.Snapshot) {
			s.DiskBusy, s.DiskDelay, s.Programs[1].Write, s.DiskWrite = 1, 60*time.Millisecond, 2e8, 2.2e8
		},
		func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 1, 60*time.Millisecond },
		func(s *sample.Snapshot) { s.CPU, s.Speed = 0.7, 0.35 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU = 0.97, 7 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU = 0.91, 4 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Slower = 0.97, 7, 1.2 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Slower = 0.97, 7, 4 },
		func(s *sample.Snapshot) { s.CPU, s.Slower = 0.97, 4 },
		func(s *sample.Snapshot) { s.CPU, s.Slower = 0.97, 1.2 },
		func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Programs[1].CPU = 0.97, 3, 0 },
		func(s *sample.Snapshot) {
			s.DiskBusy, s.DiskDelay, s.Programs[1].Write, s.DiskWrite = 1, 6*time.Millisecond, 2e8, 2.2e8
		},
		func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 1, 6*time.Millisecond },
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Zram = gb/4, 2500, true },
		func(s *sample.Snapshot) { s.Alarm, s.Programs[0].Memory = 4, 20*gb },
		func(s *sample.Snapshot) {
			s.MemFree, s.PageIns, s.PageOuts, s.Programs[1].Reserved = 2*gb, 25000, 25000, 9*gb
		},
		func(s *sample.Snapshot) { s.CPU = 0.97 },
		func(s *sample.Snapshot) { s.CPU, s.Programs = 0.97, nil },
		func(s *sample.Snapshot) { s.Programs[1].Peak, s.Programs[1].CPU = 0.99, 1.05 },
		slow(sample.Power{Draining: true}), slow(sample.Power{Starved: true}), slow(sample.Power{Hot: 0.4}), slow(sample.Power{Heat: 97}),
		slow(sample.Power{Saving: "battery saver"}), slow(sample.Power{Saving: "efficiency mode"}), slow(sample.Power{Saving: "power plan"}), slow(sample.Power{Battery: true}), slow(sample.Power{Watts: 15, MaxWatts: 15}),
		func(s *sample.Snapshot) { s.CPU, s.Speed, s.Power = 0.6, 0.8, &sample.Power{Limit: 0.7} },
		func(s *sample.Snapshot) { s.CPU, s.Speed, s.Power = 0.6, 1.2, &sample.Power{Hot: 0.3} },
		func(s *sample.Snapshot) { s.CPU, s.Speed, s.Power = 0.9, 1.2, &sample.Power{Best: 1.7, Heat: 95} },
		func(s *sample.Snapshot) { s.Commit, s.CommitLimit = 0.995, 20*gb },
		func(s *sample.Snapshot) { s.CPU, s.Fetch, s.Programs[0].CPU = 0.6, 300, 4.5 },
		func(s *sample.Snapshot) { s.Drivers = 0.8 },
		func(s *sample.Snapshot) { s.Stolen = 0.4 },
		func(s *sample.Snapshot) { s.SystemFree, s.SystemSize = gb/10, 400*gb },
		func(s *sample.Snapshot) { s.Card = &sample.Card{Memory: 8 * gb, Used: 8 * gb, Spilled: 2 * gb} },
		func(s *sample.Snapshot) { s.Sent, s.Resent = 300, 0.12 },
		func(s *sample.Snapshot) { s.Blocked = []string{"Code"} },
		func(s *sample.Snapshot) { s.MemFree, s.PageIns, s.Kernel, s.Programs = gb/4, 2500, 6*gb, nil },
		func(s *sample.Snapshot) {
			s.DiskBusy, s.DiskDelay, s.DiskWrite, s.BestWrite, s.WriteSize = 1, 60*time.Millisecond, 9e7, 2e9, 1<<19
			s.Drive = &sample.Drive{Spins: true, Heat: 90, TooHot: 86}
		},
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
	if v.Cause != NoReason || !strings.Contains(text, "the processor and the disk") || strings.Contains(text, "spare capacity") {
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
	full := func(slower float64) func(*sample.Snapshot) {
		return func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Slower = 0.97, 7, slower }
	}
	for slower, mild := range map[float64]bool{0: false, 1.1: true, 1.5: true, 2.1: false, 6: false} {
		v := Explain(with(full(slower)), "Windows")[0]
		if v.Cause != Program || v.Culprit != "Chrome" || v.Mild != mild {
			t.Errorf("%.1f times slower: %+v", slower, v)
		}
	}
	if v := Explain(with(full(6.3)), "Windows")[0]; !strings.Contains(v.Because, "about 6 times as long") {
		t.Errorf("%+v", v)
	}
	// Records from before there was a factor have only the delay, which is the least it can be.
	if v := Explain(with(func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Late = 0.97, 7, 11*time.Millisecond }), "Windows")[0]; v.Mild {
		t.Errorf("%+v", v)
	}
	// The history tells both, what was felt first.
	got := Episodes(record(12, func(m int, s *sample.Snapshot) {
		switch m {
		case 3:
			full(1.2)(s)
		case 8:
			full(4)(s)
		}
	}), "Windows")
	if len(got) != 2 || got[0].Verdict.Mild || !got[1].Verdict.Mild || got[1].From.After(got[0].From) {
		t.Errorf("%+v", got)
	}
}

func TestAdmitsAWaitWithoutACause(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Late = 20 * time.Millisecond }), "Windows")[0]
	if v.Cause != Unclear || !strings.Contains(v.Headline, "could not be identified") {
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
	if v := Explain(loading, "Windows")[0]; !v.Mild {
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
	v := Explain(with(func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay, s.Programs[1].Write, s.DiskWrite = 1, 6*time.Millisecond, 2e8, 2.2e8
	}), "Windows")[0]
	if v.Cause != Disk || !v.Mild || v.Culprit != "Code" || strings.Contains(v.Because, "spare capacity") {
		t.Errorf("%+v", v)
	}
}

func TestLinuxTellsWhetherAnybodyWaits(t *testing.T) {
	low := func(wait float64, zram bool) func(*sample.Snapshot) {
		return func(s *sample.Snapshot) {
			s.MemFree, s.PageIns, s.Zram, s.Pressure = gb/2, 900, zram, &sample.Pressure{Memory: wait, Disk: wait}
		}
	}
	if v := Explain(with(low(0.6, false)), "Linux")[0]; v.Cause != Memory || !strings.Contains(v.Because, "disk") {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(low(0.01, false)), "Linux")[0]; !v.Mild {
		t.Errorf("nobody waits: %+v", v)
	}
	if v := Explain(with(low(0.01, true)), "Linux")[0]; v.Cause != Memory || strings.Contains(v.Because, "disk") {
		t.Errorf("compressed memory is not a disk: %+v", v)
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

func TestAWarningIsNotHiddenByAHint(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.MemFree, s.Programs[1].Peak, s.Programs[1].CPU = gb/2, 0.99, 1 }), "Linux")[0]
	if v.Cause != Memory || !v.Mild {
		t.Errorf("a full core hides that memory is nearly gone: %+v", v)
	}
}

func TestMovingMemoryOutCountsToo(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.MemFree, s.PageIns, s.PageOuts, s.Pressure = gb/3, 5, 400, &sample.Pressure{Memory: 0.78, Disk: 0.77}
	}), "Linux")[0]
	if v.Cause != Memory || v.Mild {
		t.Errorf("%+v", v)
	}
}

// Seen on a simulated computer with an old hard disk: a request took seven seconds.
func TestAVerySlowDiskMovesFewPages(t *testing.T) {
	crawling := func(s *sample.Snapshot) {
		s.MemFree, s.PageIns, s.DiskBusy, s.DiskDelay = gb/4, 20, 1, 7*time.Second
	}
	if v := Explain(with(crawling), "Windows")[0]; v.Cause != Memory || v.Mild {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(crawling, func(s *sample.Snapshot) { s.MemFree = 8 * gb }), "Windows")[0]; v.Cause != Disk {
		t.Errorf("there is enough memory: %+v", v)
	}
}

// Found in the real record of 22 December, 21:14 to 21:25: only 5 % of the memory was
// free and pages came from disk, but the disk was idle and nothing was slow.
func TestLittleMemoryIsNotYetSlow(t *testing.T) {
	short := func(s *sample.Snapshot) {
		s.MemFree, s.Commit, s.PageIns, s.DiskBusy, s.DiskDelay, s.Late = 85*gb/100, 0.97, 1450, 0.08, 150*time.Microsecond, 330*time.Microsecond
	}
	if v := Explain(with(short), "Windows")[0]; v.Cause != Memory || !v.Mild {
		t.Errorf("%+v", v)
	}
	estimated := func(wait float64) func(*sample.Snapshot) {
		return func(s *sample.Snapshot) { s.Pressure = &sample.Pressure{CPU: -1, Memory: wait, Disk: -1} }
	}
	if v := Explain(with(short, estimated(0.02)), "Windows")[0]; !v.Mild {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(short, estimated(0.9)), "Windows")[0]; v.Mild || !strings.Contains(v.Because, "disk") {
		t.Errorf("%+v", v)
	}
	if got := Episodes(record(10, func(_ int, s *sample.Snapshot) { short(s) }), "Windows"); len(got) != 0 {
		t.Errorf("nobody felt this: %+v", got)
	}
}

func TestBurstsAreNotHiddenByTheMean(t *testing.T) {
	s := with(func(s *sample.Snapshot) { s.Late = 300 * time.Microsecond })
	s = append(s, with(func(s *sample.Snapshot) { s.CPU, s.Programs[0].CPU, s.Late, s.Slower = 1, 7, 16*time.Millisecond, 6 })...)
	if v := Explain(s, "Windows")[0]; v.Cause != Program || v.Culprit != "Chrome" || v.Mild {
		t.Errorf("%+v", v)
	}
}

// Both were measured: a program that filled a pipe, or read a small file from the cache
// again and again, was blamed for a disk that another one kept busy.
func TestDataThatNeverTouchesTheDisk(t *testing.T) {
	busy := func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay, s.DiskWrite, s.DiskRead = 1, 40*time.Millisecond, 1.7e9, 2e6
		s.Programs[1].Write = 1.65e9
	}
	for name, noise := range map[string]sample.Program{
		"pipe": {Name: "noise", Read: 3.1e9, Write: 3.1e9}, "cache": {Name: "noise", Read: 4.1e9},
	} {
		v := Explain(with(busy, func(s *sample.Snapshot) { s.Programs = append(s.Programs, noise) }), "Windows")[0]
		if v.Cause != Disk || v.Culprit != "Code" {
			t.Errorf("%s: %+v", name, v)
		}
	}
	alone := with(busy, func(s *sample.Snapshot) { s.Programs = []sample.Program{{Name: "noise", Read: 4.1e9}} })
	if v := Explain(alone, "Windows")[0]; v.Cause != Disk || v.Culprit != "" || strings.Contains(v.Because, "noise") {
		t.Errorf("nobody visible does it, so nobody is to blame: %+v", v)
	}
	// Small writes: the file system writes about three times as much as the program.
	small := with(busy, func(s *sample.Snapshot) {
		s.DiskWrite, s.DiskRead, s.Programs[1].Write, s.Programs[0].Write = 6e5, 0, 2e5, 2e4
	})
	if v := Explain(small, "Windows")[0]; v.Culprit != "Code" {
		t.Errorf("%+v", v)
	}
}

// Measured in a virtual machine: one program without memory, and four busy cores.
func TestStandingStillAmongBusyCores(t *testing.T) {
	got := Explain(with(func(s *sample.Snapshot) {
		s.Cores, s.CPU, s.Slower, s.Programs[0].CPU = 4, 1, 1.9, 3.9
		s.MemFree, s.PageIns, s.Pressure = gb/3, 3000, &sample.Pressure{CPU: 0.03, Memory: 0.25, Disk: 0.24}
	}), "Linux")
	if got[0].Cause != Memory || got[0].Mild || len(got) < 2 || got[1].Cause != Program {
		t.Errorf("%+v", got)
	}
}

func TestFactsAreAlwaysAList(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Hung, s.Programs = []string{"Code"}, nil }), "Windows")
	if b, err := json.Marshal(v); err != nil || strings.Contains(string(b), "null") {
		t.Errorf("%s %v", b, err)
	}
}

// Measured on a Mac with 14 GB while a program filled 18: a fifth still counted as free.
func TestMacOSHasAnOpinion(t *testing.T) {
	mac := func(alarm int) diagnosis {
		return func(s *sample.Snapshot) {
			s.CPU, s.Speed, s.DiskBusy, s.DiskDelay, s.PageOuts = -1, -1, -1, -1, -1
			s.MemTotal, s.MemFree, s.Commit, s.PageIns, s.Alarm, s.Programs[0].Memory = 14*gb, 3*gb, 0.83, 37, alarm, 18*gb
		}
	}
	v := Explain(with(mac(4)), "macOS")[0]
	if v.Cause != Memory || v.Mild || !strings.Contains(v.Because, "needs 18 GB, and there are only 14 GB") {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(mac(2)), "macOS")[0]; v.Cause != Memory || !v.Mild {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(mac(1)), "macOS")[0]; v.Cause == Memory {
		t.Errorf("%+v", v)
	}
}

type diagnosis = func(*sample.Snapshot)

func TestTheDiskMayDoMoreThanItWasAskedFor(t *testing.T) {
	// Measured on a Mac, with 64 threads that force small writes onto the disk.
	small := with(func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay, s.DiskRead, s.DiskWrite = 1, 100*time.Microsecond, 12.2e6, 227e6
		s.Programs = append(s.Programs, sample.Program{Name: "database", CPU: 0.3, Read: 11.4e6, Write: 48e6})
	})
	if v := Explain(small, "macOS")[0]; v.Cause != Disk || v.Culprit != "database" {
		t.Errorf("macOS: %+v", v)
	}
	if v := Explain(small, "Windows")[0]; v.Culprit != "" { // there the numbers of a program can mean something else
		t.Errorf("Windows: %+v", v)
	}
	small[0].Programs[0].Write, small[1].Programs[0].Write, small[2].Programs[0].Write = 30e6, 30e6, 30e6
	if v := Explain(small, "macOS")[0]; v.Culprit != "" {
		t.Errorf("two programs write nearly as much, and it blames %s", v.Culprit)
	}
}

// A browser is many pages in one program, and it knows itself which one is busy.
func TestAdviceForABrowser(t *testing.T) {
	stuck := func(name string) []sample.Snapshot {
		return with(func(s *sample.Snapshot) {
			p := &s.Programs[0]
			p.Name, p.Peak, p.CPU, p.By = name, 1, 1, "Slack"
		})
	}
	const key = "Press Shift+Esc in Chrome to see what each tab uses, and close the busiest one."
	for system, want := range map[string]string{"Windows": key, "Linux": key, "macOS": "If Chrome is the program that feels slow, give it time. If it stays like this without doing anything useful, save your work in it, close it and open it again."} {
		if v := Explain(stuck("Chrome"), system)[0]; v.Cause != OneCore || v.Advice != want || strings.Contains(v.Because, "Slack") {
			t.Errorf("%s: %+v", system, v)
		}
	}
	if v := Explain(stuck("Opera"), "Windows")[0]; strings.Contains(v.Advice, "Shift") { // its makers do not say which key it is
		t.Error(v.Advice)
	}
}

func TestAdviceForWSL(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.MemFree, s.PageIns, s.PageOuts, s.Programs[0] = gb/4, 2500, 2500, sample.Program{Name: "WSL", Memory: 9 * gb}
	}), "Windows")[0]
	if v.Cause != Memory || !strings.Contains(v.Advice, "run wsl --shutdown") {
		t.Errorf("%+v", v)
	}
}

// These six came from a reviewer. Each one was a wrong answer on an ordinary computer.
func TestLittleMemoryDoesNotHideADisk(t *testing.T) {
	all := Explain(with(func(s *sample.Snapshot) {
		s.MemFree, s.DiskBusy, s.DiskDelay, s.DiskWrite = 2*gb, 1, 300*time.Millisecond, 2e7
	}), "Windows")
	if all[0].Cause != Disk || all[0].Mild {
		t.Errorf("%+v", all[0])
	}
	s := record(3, func(_ int, s *sample.Snapshot) { s.MemFree, s.DiskBusy, s.DiskDelay = 2*gb, 1, 300*time.Millisecond })
	if got := Episodes(s, "Windows"); len(got) != 1 || got[0].Verdict.Cause != Disk {
		t.Errorf("not in the record: %+v", got)
	}
}

func TestWorkWithFilesIsNotALackOfMemory(t *testing.T) {
	server := func(s *sample.Snapshot) {
		s.Cores, s.CPU, s.MemTotal, s.MemFree = 128, 0.5, 256*gb, 2*gb
		s.PageIns, s.PageOuts = 150, 0
		s.Pressure = &sample.Pressure{CPU: 0, Memory: 0, Disk: 0.2}
	}
	if v := Explain(with(server), "Linux")[0]; v.Cause == Memory && !v.Mild {
		t.Errorf("%+v", v)
	}
	swapping := func(s *sample.Snapshot) {
		s.PageIns, s.PageOuts, s.Pressure = 3000, 3000, &sample.Pressure{Memory: 0.3, Disk: 0.9}
	}
	if v := Explain(with(server, swapping), "Linux")[0]; v.Cause != Memory || v.Mild {
		t.Errorf("%+v", v)
	}
}

func TestATenthOfALotIsEnough(t *testing.T) {
	if v := Explain(with(func(s *sample.Snapshot) { s.MemTotal, s.MemFree = 256*gb, 24*gb }), "Linux")[0]; v.Cause != NoReason {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(func(s *sample.Snapshot) { s.MemTotal, s.MemFree = 256*gb, 2*gb }), "Linux")[0]; v.Cause != Memory {
		t.Errorf("%+v", v)
	}
}

func TestTheEndOfTurboIsNoSlowdown(t *testing.T) {
	compile := func(s *sample.Snapshot) {
		s.CPU, s.Speed, s.Slower, s.Power = 1, 1.12, 1.2, &sample.Power{Best: 1.6}
		s.Programs[0].Name, s.Programs[0].CPU = "Go", 0.95*float64(s.Cores)
	}
	all := Explain(with(compile), "Linux")
	if all[0].Cause != Program {
		t.Errorf("%+v", all[0])
	}
	for _, v := range all {
		if v.Cause == Slowed && !v.Mild {
			t.Errorf("%+v", v)
		}
	}
	if v := Explain(with(compile, func(s *sample.Snapshot) { s.Speed = 0.9 }), "Linux")[0]; v.Cause != Slowed {
		t.Errorf("less than its makers promise: %+v", v)
	}
}

func TestTheDiskHasAName(t *testing.T) {
	s := with(func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay, s.Disk = 1, 80*time.Millisecond, "E:" })
	s[len(s)-1].Disk, s[len(s)-1].DiskBusy = "C:", 0.9
	if v := Explain(s, "Windows")[0]; v.Cause != Disk || !slices.Contains(v.Facts, Fact{"this disk", "E:", ""}) {
		t.Errorf("%+v", v)
	}
}

func TestOneAlarmIsNotEnough(t *testing.T) {
	calm := func(s *sample.Snapshot) { s.Alarm = 1 }
	s := with(calm)
	s[len(s)-1].Alarm = 4
	if v := Explain(s, "macOS")[0]; v.Cause == Memory {
		t.Errorf("%+v", v)
	}
}

// A slowdown of 45 seconds is one of 45 seconds, although it is found by looking at twenty
// seconds at a time.
func TestEpisodesBeginAndEndWhereTheyDo(t *testing.T) {
	var s []sample.Snapshot
	for i := range 60 {
		x := calm()
		if x.Time = noon.Add(time.Duration(i) * 5 * time.Second); i >= 20 && i < 29 {
			x.DiskBusy, x.DiskDelay = 1, 80*time.Millisecond
		}
		s = append(s, x)
	}
	got := Episodes(s, "Windows")
	if len(got) != 1 || !got[0].From.Equal(s[19].Time) || !got[0].To.Equal(s[28].Time) {
		t.Errorf("%+v", got)
	}
}

// These came from a reviewer who tried to make the record say something false.
func TestTwoThingsAtOnce(t *testing.T) {
	s := record(5, func(_ int, s *sample.Snapshot) {
		s.CPU, s.Programs[0].CPU, s.Slower = 1, 0.9*float64(s.Cores), 3
		s.Sent, s.Resent = 200, 0.3
	})
	got := Episodes(s, "Windows")
	if len(got) != 2 || got[0].Verdict.Cause != Program || got[1].Verdict.Cause != Network {
		t.Errorf("%+v", got)
	}
}

func TestOneBuildIsOneEvent(t *testing.T) {
	s := record(60, func(m int, s *sample.Snapshot) {
		s.CPU, s.Slower = 1, 3
		s.Programs[0].Name, s.Programs[0].CPU, s.Programs[1].Name, s.Programs[1].CPU = "MSVC", 0.9*float64(s.Cores), "MSBuild", 0.05*float64(s.Cores)
		if m%2 == 1 {
			s.Programs[0].CPU, s.Programs[1].CPU = s.Programs[1].CPU, s.Programs[0].CPU
		}
	})
	got := Episodes(s, "Windows")
	if len(got) != 1 || got[0].Verdict.Cause != Crowd || got[0].lasts() < 59*time.Minute || !strings.Contains(got[0].Verdict.Because, "MSBuild") || !strings.Contains(got[0].Verdict.Because, "MSVC") {
		t.Errorf("%+v", got)
	}
}

func TestOneProgramAfterTheOther(t *testing.T) {
	s := record(40, func(m int, s *sample.Snapshot) {
		s.CPU, s.Slower, s.Programs[0].CPU = 1, 3, 0.9*float64(s.Cores)
		if s.Programs[0].Name = "Blender"; m >= 20 {
			s.Programs[0].Name = "FFmpeg"
		}
	})
	if got := Episodes(s, "Windows"); len(got) != 2 || got[0].Verdict.Culprit == got[1].Verdict.Culprit || got[0].Verdict.Culprit == "" {
		t.Errorf("%+v", got)
	}
}

func TestHoursComeBeforeSeconds(t *testing.T) {
	s := record(130, func(m int, s *sample.Snapshot) {
		if m < 120 {
			s.CPU, s.Slower, s.Programs[0].CPU, s.Programs[1].CPU = 1, 2, 0.4*float64(s.Cores), 0.4*float64(s.Cores)
		} else if m == 125 {
			s.CPU, s.Slower, s.Programs[0].CPU = 1, 2, float64(s.Cores)
		}
	})
	if got := Episodes(s, "Windows"); len(got) != 2 || got[0].Verdict.Cause != Crowd || got[1].Verdict.Cause != Program || got[1].Ongoing {
		t.Errorf("%+v", got)
	}
}

func TestStillGoingOn(t *testing.T) {
	s := record(10, func(m int, s *sample.Snapshot) {
		if m >= 5 {
			s.DiskBusy, s.DiskDelay = 1, 80*time.Millisecond
		}
	})
	got := Episodes(s, "Windows")
	if len(got) != 1 || !got[0].Ongoing || got[0].Present().Headline != "Your disk is overloaded." || got[0].Verdict.Headline != "Your disk was overloaded." || got[0].Measured == nil || got[0].Measured.DiskBusy != 1 {
		t.Errorf("%+v", got)
	}
}

func TestAHotCardIsNotAHint(t *testing.T) {
	hot := func(s *sample.Snapshot) { s.GPU, s.Card = 0.99, &sample.Card{Heat: 95, TooHot: 95} }
	if got := Episodes(record(3, func(_ int, s *sample.Snapshot) { hot(s) }), "Windows"); len(got) != 1 || !strings.Contains(got[0].Verdict.Headline, "too hot") {
		t.Errorf("%+v", got)
	}
}

func TestADiskThatDoesNotAnswer(t *testing.T) {
	s := with(func(s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 0.95, 0 })
	for i := range s[1:] {
		s[i+1].DiskDelay = 5 * time.Second
	}
	if v := Explain(s, "Windows")[0]; v.Cause != Disk || v.Mild {
		t.Errorf("%+v", v)
	}
}

func TestBelowSomethingWorseItIsNotNormal(t *testing.T) {
	all := Explain(with(func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay, s.Programs[1].Peak, s.Programs[1].CPU = 1, 800*time.Millisecond, 1, 1
	}), "Windows")
	if len(all) != 2 || all[1].Headline != "Code is using a full processor core." {
		t.Errorf("%+v", all)
	}
}

func TestNamesInAList(t *testing.T) {
	if got := list([]string{"Command and Conquer", "a, b", "Edge"}); got != "Command & Conquer, a b and Edge" {
		t.Error(got)
	}
}

func TestWhatFollowsDoesNotHideIt(t *testing.T) {
	s := record(15, func(int, *sample.Snapshot) {})
	for i := range s {
		if i >= 12 && i < 19 {
			s[i].DiskBusy, s[i].DiskDelay = 1, 80*time.Millisecond
		} else if i >= 19 {
			s[i].CPU, s[i].Slower, s[i].Programs[0].CPU, s[i].Programs[1].CPU = 1, 2, 0.4*float64(s[i].Cores), 0.4*float64(s[i].Cores)
		}
	}
	if got := Episodes(s, "Windows"); len(got) != 2 || got[0].Verdict.Cause != Crowd || got[1].Verdict.Cause != Disk {
		t.Errorf("%+v", got)
	}
}

func TestOneAfterTheOtherDoesNotOverlap(t *testing.T) {
	s := record(8, func(m int, s *sample.Snapshot) {
		s.CPU, s.Slower, s.Programs[0].CPU = 1, 3, 0.9*float64(s.Cores)
		if s.Programs[0].Name = "a"; m >= 4 {
			s.Programs[0].Name = "b"
		}
	})
	got := Episodes(s, "Windows")
	sort.Slice(got, func(i, j int) bool { return got[i].From.Before(got[j].From) })
	if len(got) != 2 || got[0].To.After(got[1].From) {
		t.Errorf("%+v", got)
	}
}

func TestTwoDisksAreNotMixed(t *testing.T) {
	s := with(func(s *sample.Snapshot) {
		s.Disk, s.DiskBusy, s.DiskDelay, s.DiskRead = "D:", 0.95, time.Millisecond, 5e8
	})
	for i := range s {
		if i%2 == 1 {
			s[i].Disk, s[i].DiskBusy, s[i].DiskDelay, s[i].DiskRead = "C:", 0.9, 50*time.Millisecond, 1e4
		}
	}
	if m := average(s); m.Disk != "D:" || m.DiskDelay != time.Millisecond || m.DiskRead != 5e8 {
		t.Errorf("%s %v %v", m.Disk, m.DiskDelay, m.DiskRead)
	}
}

// Measured in a container with 300 MB: a program that needs 450 MB waited for 12,000 pages per
// second, but the disk was so fast that the kernel counted only a third of the time as waiting.
func TestThrashingOnAFastDisk(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.Cores, s.CPU, s.MemTotal, s.MemFree, s.PageIns, s.PageOuts, s.Thrash = 2, 0.3, 300<<20, 9<<20, 25000, 26000, 49000
		s.Pressure = &sample.Pressure{CPU: 0, Memory: 0.03, Disk: 0.14}
		s.Programs = []sample.Program{{Name: "induce", CPU: 0.5, Memory: 280 << 20}}
	}), "Linux")[0]
	if v.Cause != Memory || v.Mild {
		t.Errorf("%+v", v)
	}
}

func TestLinuxEndsAProgram(t *testing.T) {
	s := record(5, func(m int, s *sample.Snapshot) {})
	s[30].Killed = 1
	got := Episodes(s, "Linux")
	if len(got) != 1 || got[0].Verdict.Cause != Killed || got[0].lasts() > 5*time.Second {
		t.Errorf("%+v", got)
	}
}
