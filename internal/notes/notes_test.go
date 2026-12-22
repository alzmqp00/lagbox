package notes

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func ev(provider string, id int, after time.Duration, data ...string) event {
	e := event{provider: provider, id: id, time: noon.Add(after)}
	for _, d := range data {
		name, value, named := strings.Cut(d, "=")
		if !named {
			name, value = "", d
		}
		e.data = append(e.data, field{name, value})
	}
	return e
}

func one(t *testing.T, events ...event) Note {
	t.Helper()
	notes := summarize(events)
	if len(notes) != 1 {
		t.Fatalf("want one note, got %+v", notes)
	}
	return notes[0]
}

func TestEveryKind(t *testing.T) {
	app := func(provider string, id int) []event {
		var all []event
		for i := range 3 {
			all = append(all, ev(provider, id, time.Duration(i)*time.Hour, "AppName=chrome.exe"))
		}
		return all
	}
	for _, c := range []struct {
		events  []event
		kind    Kind
		serious bool
		subject string
		has     string
	}{
		{[]event{ev(kernelPower, 86, 0)}, TooHot, true, "", "switched itself off"},
		{[]event{ev(kernelPower, 88, 0)}, TooHot, true, "", "hibernation"},
		{[]event{ev(kernelPower, 41, 0, "BugcheckCode=159", "PowerButtonTimestamp=5")}, BlueScreen, false, "", "code 0x9F"},
		{[]event{ev(wer, 1001, 0, "param1=0x0000009f (0x3, 0x0)", `param2=C:\Windows\MEMORY.DMP`)}, BlueScreen, false, "", "code 0x9F"},
		{[]event{ev(kernelPower, 41, 0, "BugcheckCode=0", "PowerButtonTimestamp=5", "SleepInProgress=6")}, SuddenStop, false, "", "power button"},
		{[]event{ev(kernelPower, 41, 0, "PowerButtonTimestamp=0", "LongPowerButtonPressDetected=true")}, SuddenStop, false, "", "power button"},
		{[]event{ev(kernelPower, 41, 0, "PowerButtonTimestamp=0", "SleepInProgress=4")}, SuddenStop, false, "", "sleep"},
		{[]event{ev(kernelPower, 41, 0, "BugcheckCode=0", "PowerButtonTimestamp=0", "SleepInProgress=false")}, SuddenStop, false, "", "could not tell"},
		{[]event{ev("EventLog", 6008, 0, "12:00", "today")}, SuddenStop, false, "", "could not tell"},
		{[]event{ev(whea, 1, 0)}, HardwareError, true, "", "could not recover"},
		{[]event{ev(whea, 18, 0)}, HardwareError, true, "", "could not recover"},
		{[]event{ev(whea, 20, 0)}, HardwareError, true, "", "could not recover"},
		{[]event{ev(whea, 46, 0)}, HardwareError, true, "", "could not recover"},
		{[]event{ev(whea, 19, 0)}, HardwareError, false, "", "processor"},
		{[]event{ev(whea, 47, 0)}, MemoryError, true, "", "memory"},
		{[]event{ev(whea, 17, 0, `PrimaryDeviceName=PCI\VEN_8086&DEV_7ab8&SUBSYS_1\3&SERIAL`)}, HardwareError, false, "8086:7AB8", "connection error"},
		{[]event{ev("disk", 7, 0, `\Device\Harddisk1\DR1`)}, DiskError, true, "Disk 1", "Disk 1 had a damaged spot"},
		{[]event{ev("disk", 11, 0, `\Device\Harddisk1\DR1`)}, DiskError, false, "Disk 1", "controls"},
		{[]event{ev("disk", 51, 0, "?")}, DiskError, false, "", "A disk had an error"},
		{[]event{ev("disk", 153, 0, `\Device\Harddisk0\DR0`, "0x10", "0")}, DiskError, false, "Disk 0", "repeated"},
		{[]event{ev("disk", 154, 0, `\Device\Harddisk0\DR0`)}, DiskError, true, "Disk 0", "hardware error"},
		{[]event{ev("stornvme", 129, 0, `\Device\RaidPort0`)}, DiskError, false, "", "reset"},
		{[]event{ev("Ntfs", 55, 0, "DriveName=c:")}, FileSystemHarm, true, "C:", "drive C:"},
		{[]event{ev("Microsoft-Windows-Ntfs", 55, 0, `DriveName=\Device\HarddiskVolume3`)}, FileSystemHarm, true, "", "on a drive"},
		{[]event{ev(exhaustion, 2004, 0, "Process_1/Name=chrome.exe")}, OutOfMemory, false, "chrome", "chrome was using the most"},
		{[]event{ev(exhaustion, 2004, 0)}, OutOfMemory, false, "", "extra space"},
		{[]event{ev("Display", 4101, 0, "nvlddmkm")}, GraphicsReset, false, "nvlddmkm", "graphics driver"},
		{[]event{ev("Tcpip", 4231, 0), ev("Tcpip", 4266, time.Hour), ev("Tcpip", 4227, 2*time.Hour)}, NoPorts, false, "", "no free network port"},
		{app("Application Hang", 1002), Hang, false, "chrome", "chrome stopped responding 3 times."},
		{app("Application Error", 1000), Crash, false, "chrome", "chrome crashed 3 times."},
		{[]event{ev(processor, 37, 0, "CapDurationInSeconds=71")}, Firmware, false, "", "for 71 seconds"},
		{[]event{ev(processor, 37, 0, "CapDurationInSeconds=1")}, Firmware, false, "", "for 1 second,"},
	} {
		n := one(t, c.events...)
		if n.Kind != c.kind || n.Serious != c.serious || n.Subject != c.subject || !strings.Contains(n.Text, c.has) {
			t.Errorf("%s %d %v: got %+v", c.events[0].provider, c.events[0].id, c.events[0].data, n)
		}
	}
}

func TestMerging(t *testing.T) {
	n := one(t, ev(kernelPower, 86, time.Hour), ev(kernelPower, 86, 0), ev(kernelPower, 86, 2*time.Hour))
	if n.Count != 3 || !n.First.Equal(noon) || !n.Time.Equal(noon.Add(2*time.Hour)) {
		t.Errorf("%+v", n)
	}

	var many []event
	for i := range often {
		many = append(many, ev("disk", 153, time.Duration(i)*time.Minute, `\Device\Harddisk0\DR0`))
	}
	if n := one(t, many...); !n.Serious {
		t.Error("five repeated requests are not serious")
	}
	for i := range stutter {
		many = append(many, ev(whea, 17, time.Duration(i)*time.Minute, "VendorID=0x8086", "DeviceID=0x1"))
	}
	if notes := summarize(many); len(notes) != 2 || !slices.ContainsFunc(notes, func(n Note) bool { return strings.Contains(n.Text, "stutter") }) {
		t.Errorf("%+v", notes)
	}

	// Cores report the same moment, so their seconds are not added up.
	n = one(t,
		ev(processor, 37, 0, "Number=0", "CapDurationInSeconds=300"), ev(processor, 37, 0, "Number=1", "CapDurationInSeconds=300"),
		ev(processor, 37, time.Hour, "Number=0", "CapDurationInSeconds=40"))
	if n.Count != 2 || !strings.Contains(n.Text, "340 seconds") {
		t.Errorf("%+v", n)
	}
}

func TestEverydayCrashesAreLeftOut(t *testing.T) {
	notes := summarize([]event{
		ev("Application Error", 1000, 0, "a.exe"), ev("Application Error", 1000, 0, "a.exe"),
		ev("Application Error", 1000, 0, "b.exe"), ev("Application Hang", 1002, 0, "a.exe"),
	})
	if len(notes) != 0 {
		t.Errorf("%+v", notes)
	}
}

func TestOneStopIsToldOnce(t *testing.T) {
	unknown := ev(kernelPower, 41, 0, "BugcheckCode=0")
	again := ev("EventLog", 6008, 4*time.Second)
	if n := one(t, unknown, again); n.Count != 1 {
		t.Errorf("%+v", n)
	}
	dump := ev(wer, 1001, time.Minute, "0x0000009f (0x3)")
	for _, stopped := range []event{ev(kernelPower, 41, 0, "BugcheckCode=159"), unknown} {
		if n := one(t, stopped, again, dump); n.Kind != BlueScreen || n.Count != 1 {
			t.Errorf("%+v", n)
		}
	}
	later := ev("EventLog", 6008, time.Hour)
	if n := one(t, unknown, later); n.Count != 2 {
		t.Errorf("%+v", n)
	}
}

func TestNewestFirst(t *testing.T) {
	notes := summarize([]event{ev(kernelPower, 86, 0), ev(whea, 1, time.Hour)})
	if len(notes) != 2 || notes[0].Kind != HardwareError {
		t.Errorf("%+v", notes)
	}
}

const private = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Application Error'/><EventID>1000</EventID>` +
	`<TimeCreated SystemTime='2026-12-10T16:25:09.0016557Z'/><Computer>SECRET-PC</Computer><Security UserID='S-1-5-21-1-2-3-1001'/></System><EventData>` +
	`<Data Name='AppName'>C:\Users\alice\tool&#x202e;.exe</Data><Data Name='AppPath'>C:\Users\alice\tool.exe</Data></EventData></Event>`

const userData = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Resource-Exhaustion-Detector'/>` +
	`<EventID>2004</EventID><TimeCreated SystemTime='2026-12-10T16:25:09Z'/><Computer>SECRET-PC</Computer></System><UserData><MemoryExhaustionInfo xmlns='x'>` +
	`<ProcessInfo><Process_1><Name>chrome.exe</Name><ID>4</ID></Process_1><Process_2><Name>other.exe</Name></Process_2></ProcessInfo></MemoryExhaustionInfo></UserData></Event>`

func TestNothingPrivateGetsOut(t *testing.T) {
	e, ok := parse(private)
	if !ok || e.id != 1000 {
		t.Fatalf("%v %+v", ok, e)
	}
	n := one(t, e, e, e)
	for _, text := range []string{n.Text, n.Subject} {
		for _, secret := range []string{"alice", "SECRET", `\`, "S-1-5", "\u202e"} {
			if strings.Contains(text, secret) {
				t.Errorf("%q contains %q", text, secret)
			}
		}
	}
	if got := program(strings.Repeat("é", 100)); len([]rune(got)) != longest {
		t.Errorf("not cut: %q", got)
	}

	e, ok = parse(userData)
	if n := one(t, e); !ok || n.Subject != "chrome" {
		t.Errorf("%v %+v", ok, n)
	}
	if _, ok := parse("<Event><System>"); ok {
		t.Error("half a record was accepted")
	}
}

func TestNamesOfPrograms(t *testing.T) {
	for file, want := range map[string]string{
		`C:\Windows\System32\svchost.exe_wuauserv`: "svchost", "ȺȺȺȺȺ.exe": "ȺȺȺȺȺ", "my.exercise.EXE": "my.exercise", "nvlddmkm": "nvlddmkm", ".exe": "", "": "",
	} {
		if got := program(file); got != want {
			t.Errorf("%q: %q", file, got)
		}
	}
}
