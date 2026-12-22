package diagnose

import (
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

func TestCausesThatATaskManagerDoesNotShow(t *testing.T) {
	type s = *sample.Snapshot
	for _, c := range []struct {
		name   string
		change func(s)
		cause  Cause
		mild   bool
		says   string // a part of the headline or the reason
	}{
		{"laptop at 97 degrees", func(x s) { x.CPU, x.Speed, x.Power = 0.9, 0.6, &sample.Power{Heat: 97, Watts: 28, Limit: 0.6} }, Slowed, false, "97 °C hot"},
		{"heat counts more than a battery that empties", func(x s) { x.CPU, x.Speed, x.Power = 0.9, 0.6, &sample.Power{Heat: 97, Draining: true} }, Slowed, false, "too hot"},
		{"Linux says only that the heat began", func(x s) { x.CPU, x.Speed, x.Power = 0.9, 1.1, &sample.Power{Heat: 95, Hot: 0.01} }, Slowed, false, "too hot"},
		{"weak charger", func(x s) { x.CPU, x.Speed, x.Power = 0.9, 0.6, &sample.Power{Draining: true} }, Slowed, false, "charger"},
		{"power limit after the first half minute", func(x s) {
			x.CPU, x.Speed, x.Slower, x.Power = 0.97, 1.15, 1.2, &sample.Power{Best: 1.7, Watts: 45, Heat: 78}
		}, Slowed, true, "limited to about 45 W"},
		{"the firmware holds it back and does not say why", func(x s) { x.CPU, x.Speed, x.Power = 0.6, 0.7, &sample.Power{Limit: 0.7} }, Slowed, false, "does not report"},
		{"power plan", func(x s) { x.CPU, x.Speed, x.Power = 0.6, 0.5, &sample.Power{Cap: 0.5, Saving: "power plan"} }, Slowed, false, "power plan"},
		{"virtual memory nearly full", func(x s) { x.Commit, x.CommitLimit = 0.96, 20*gb }, Promised, true, "still free"},
		{"virtual memory full", func(x s) { x.Commit, x.CommitLimit = 0.99, 20*gb }, Promised, false, "although 7.0 GB"},
		{"eight threads that move data", func(x s) { x.CPU, x.Fetch, x.Programs[0].CPU = 0.69, 232, 4 }, Traffic, false, "3 times"},
		{"half as much, on a computer that we know", func(x s) { x.CPU, x.Fetch, x.UsualFetch = 0.35, 188, 62 }, Traffic, false, "as usual"},
		{"bad driver", func(x s) { x.Drivers = 0.7 }, Driver, false, "70%"},
		{"busy host", func(x s) { x.Stolen = 0.3 }, Host, false, "30%"},
		{"failing disk", func(x s) { x.Drive = &sample.Drive{Failing: "failing"} }, Failing, false, "failing"},
		{"little room", func(x s) { x.SystemFree, x.SystemSize = 6*gb, 400*gb }, NoRoom, true, "nearly full"},
		{"no room", func(x s) { x.SystemFree, x.SystemSize = gb/10, 400*gb }, NoRoom, false, "is full"},
		{"textures that do not fit", func(x s) { x.Card = &sample.Card{Memory: 4 * gb, Used: 39 * gb / 10, Spilled: 2 * gb} }, CardMemory, false, "graphics card is full"},
		{"bad wireless network", func(x s) { x.Sent, x.Resent = 200, 0.09 }, Network, false, "9 of 100"},
		{"network drive that is gone", func(x s) { x.Blocked = []string{"Code"} }, Blocked, false, "does not respond"},
		{"hot disk", func(x s) {
			x.DiskBusy, x.DiskDelay, x.DiskWrite, x.Drive = 1, 40*time.Millisecond, 5e7, &sample.Drive{Heat: 87, TooHot: 86}
		}, Disk, false, "disk is too hot"},
		{"full write buffer", func(x s) {
			x.DiskBusy, x.DiskDelay, x.DiskWrite, x.BestWrite, x.WriteSize = 1, 40*time.Millisecond, 9e7, 1.8e9, 512<<10
		}, Disk, false, "20 times as fast before"},
		{"driver that keeps memory", func(x s) { x.MemFree, x.PageIns, x.Kernel = gb/4, 2500, 7*gb }, Memory, false, "does not release memory"},

		// None of these is a problem.
		{"resting processor", func(x s) { x.CPU, x.Speed, x.Fetch, x.Power = 0.05, 0.3, 240, &sample.Power{Limit: 0.5, Heat: 95} }, NoReason, false, ""},
		{"warm but fast", func(x s) { x.CPU, x.Speed, x.Power = 0.7, 1.4, &sample.Power{Heat: 93, Limit: 1, Best: 1.5} }, NoReason, false, ""},
		{"battery saver without need for speed", func(x s) { x.CPU, x.Speed, x.Power = 0.2, 0.5, &sample.Power{Saving: "battery saver", Battery: true} }, NoReason, false, ""},
		{"battery care of a laptop", func(x s) { x.Power = &sample.Power{Draining: true} }, NoReason, false, ""},
		{"a game fills the graphics memory", func(x s) { x.Card = &sample.Card{Memory: 8 * gb, Used: 8 * gb, Spilled: gb / 4} }, NoReason, false, ""},
		{"a few lost packets", func(x s) { x.Sent, x.Resent = 5, 0.4 }, NoReason, false, ""},
		{"a slow laptop memory", func(x s) { x.CPU, x.Fetch, x.UsualFetch = 0.5, 165, 130 }, NoReason, false, ""},
		{"small writes are slow anyway", func(x s) {
			x.DiskBusy, x.DiskDelay, x.DiskWrite, x.BestWrite, x.WriteSize = 1, 2*time.Millisecond, 9e6, 1.8e9, 4<<10
		}, Disk, true, "wait only briefly"},
		{"large disk that is 97 % full", func(x s) { x.SystemFree, x.SystemSize = 60*gb, 2000*gb }, NoReason, false, ""},
		{"waiting behind a slow disk", func(x s) {
			x.Blocked, x.DiskBusy, x.DiskDelay = []string{"Code"}, 1, 900*time.Millisecond
		}, Disk, false, "to wait."},
	} {
		v := Explain(with(c.change), "Windows")[0]
		if v.Cause != c.cause || v.Mild != c.mild || !strings.Contains(v.Headline+" "+v.Because, c.says) {
			t.Errorf("%s: %s (mild %v)\n\t%s %s", c.name, v.Cause, v.Mild, v.Headline, v.Because)
		}
	}
}

func TestHintsAreNotLags(t *testing.T) {
	for name, change := range map[string]func(*sample.Snapshot){
		"failing disk": func(s *sample.Snapshot) { s.Drive = &sample.Drive{Failing: "failing"} },
		"little room":  func(s *sample.Snapshot) { s.SystemFree, s.SystemSize = 6*gb, 400*gb },
		"promised":     func(s *sample.Snapshot) { s.Commit, s.CommitLimit = 0.96, 20*gb },
	} {
		if got := Episodes(record(5, func(_ int, s *sample.Snapshot) { change(s) }), "Windows"); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
		// A hint must not hide a lag either.
		both := record(5, func(_ int, s *sample.Snapshot) { change(s); s.CPU, s.Programs[0].CPU, s.Slower = 1, 7, 4 })
		if got := Episodes(both, "Windows"); len(got) != 1 || got[0].Verdict.Cause != Program {
			t.Errorf("%s hides the lag: %+v", name, got)
		}
	}
}

func TestOneSnapshotKnowsMoreWithAPast(t *testing.T) {
	busy := func(s *sample.Snapshot) { s.CPU, s.Fetch = 0.4, 170 }
	now := with(busy)
	if v := Explain(now, "Windows")[0]; v.Cause != NoReason {
		t.Errorf("%+v", v)
	}
	past := with(func(s *sample.Snapshot) { s.CPU, s.Fetch = 0.4, 60 })
	Remember(past, now)
	if v := Explain(now, "Windows")[0]; v.Cause != Traffic || v.Mild {
		t.Errorf("%+v", v)
	}
}

// Measured on a rented Windows computer with 8 GB while a program filled 10. Windows
// still called 13 % of the memory free, and the program had only 1.3 GB left in it.
func TestThrashingWithFreeMemory(t *testing.T) {
	thrashing := func(s *sample.Snapshot) {
		s.Cores, s.CPU, s.MemTotal, s.MemFree, s.Commit, s.CommitLimit = 2, 0.45, 8*gb, 104*gb/100, 0.95, 12*gb
		s.PageIns, s.PageOuts, s.Thrash, s.Pressure = 24887, 24872, 16000, &sample.Pressure{CPU: -1, Memory: 1, Disk: -1}
		s.DiskBusy, s.DiskDelay = 0.89, 700*time.Microsecond
		s.Programs = []sample.Program{{Name: "induce", CPU: 0.22, Memory: 13 * gb / 10, Reserved: 101 * gb / 10, Faults: 24000}, {Name: "Windows itself", CPU: 0.54, Memory: gb / 32}}
	}
	v := Explain(with(thrashing), "Windows")[0]
	if v.Cause != Memory || v.Mild || v.Culprit != "induce" || !strings.Contains(v.Because, "needs 10 GB, and there are only 8.0 GB") {
		t.Errorf("%+v", v)
	}
	// A program that is being loaded only reads, and copying a file does not make anybody wait for pages.
	for name, change := range map[string]func(*sample.Snapshot){
		"loading": func(s *sample.Snapshot) { s.PageOuts, s.Thrash, s.MemFree = 0, 0, 2*gb },
		"nobody waits": func(s *sample.Snapshot) {
			s.Pressure, s.MemFree = &sample.Pressure{CPU: -1, Memory: 0.05, Disk: -1}, 3*gb/2
		},
		"enough memory": func(s *sample.Snapshot) { s.MemFree = 3 * gb },
	} {
		if v := Explain(with(thrashing, change), "Windows")[0]; v.Cause == Memory && !v.Mild {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// Seen in the window: the first seconds of a traffic jam had no culprit yet, and were
// listed as an event of their own.
func TestTheBeginningOfAJamIsNotAnotherJam(t *testing.T) {
	s := record(6, func(int, *sample.Snapshot) {})
	for i := 24; i < 42; i++ {
		s[i].CPU, s[i].Fetch, s[i].UsualFetch, s[i].Programs[0].CPU = 0.69, 232, 62, 5
	}
	if got := Episodes(s, "Windows"); len(got) != 1 || got[0].Verdict.Culprit != "Chrome" {
		t.Errorf("%+v", got)
	}
}

// Seen on a rented computer with two processors, which stood still for a moment while
// one program kept a core busy.
func TestAMomentDoesNotHideWhatGoesOn(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) {
		s.Cores, s.CPU, s.Worst, s.Programs[1].Peak, s.Programs[1].CPU = 2, 0.6, 141*time.Millisecond, 0.98, 0.98
	}), "Windows")
	if v[0].Cause != OneCore || len(v) < 2 || v[1].Cause != Stutter {
		t.Errorf("%+v", v)
	}
}

func TestAServerIsNotABrokenDevice(t *testing.T) {
	busy := func(s *sample.Snapshot) { s.Drivers = 0.6 }
	if v := Explain(with(busy), "Linux")[0]; v.Cause != Driver {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(busy, func(s *sample.Snapshot) { s.Sent = 40000 }), "Linux")[0]; v.Cause == Driver {
		t.Errorf("%+v", v)
	}
}

// This happened on a computer of GitHub: 11 % of the time went to others, and the disk was
// what everybody waited for.
func TestABusyHostIsNotAlwaysTheReason(t *testing.T) {
	slow := func(s *sample.Snapshot) { s.Stolen, s.DiskBusy, s.DiskDelay = 0.11, 1, 8*time.Millisecond }
	if v := Explain(with(slow), "Linux")[0]; v.Cause != Disk {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(slow, func(s *sample.Snapshot) { s.DiskDelay = 40 * time.Millisecond }), "Linux")[0]; v.Cause != Disk {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(func(s *sample.Snapshot) { s.Stolen, s.CPU = 0.15, 0.95 }), "Linux")[0]; v.Cause != Host || v.Mild {
		t.Errorf("%+v", v)
	}
}

func TestNetworkPorts(t *testing.T) {
	v := Explain(with(func(s *sample.Snapshot) { s.Ports, s.Programs[1].Ports = 0.97, 15800 }), "Windows")[0]
	if v.Cause != Ports || v.Culprit != "Code" || !strings.Contains(v.Because, "15892 of the 16384 ports") {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(func(s *sample.Snapshot) { s.Ports, s.Programs[1].Ports = 0.97, 200 }), "Windows")[0]; v.Cause != Ports || v.Culprit != "" {
		t.Errorf("%+v", v)
	}
	if v := Explain(with(func(s *sample.Snapshot) { s.Ports = 0.6 }), "Windows")[0]; v.Cause != NoReason {
		t.Errorf("%+v", v)
	}
}
