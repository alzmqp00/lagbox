// Package notes finds, in the records the operating system keeps about itself,
// the few entries that explain a slow, freezing or suddenly switched off
// computer, and says each in one sentence.
//
// A record also names the computer, users and files. None of that may leave
// this package, so only chosen fields are ever copied into a note.
package notes

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

type Kind string

const (
	TooHot         Kind = "too-hot"
	SuddenStop     Kind = "sudden-stop"
	BlueScreen     Kind = "blue-screen"
	Firmware       Kind = "slowed-by-firmware"
	DiskError      Kind = "disk-error"
	HardwareError  Kind = "hardware-error"
	MemoryError    Kind = "memory-error"
	OutOfMemory    Kind = "out-of-memory"
	GraphicsReset  Kind = "graphics-reset"
	NoPorts        Kind = "no-network-ports"
	FileSystemHarm Kind = "file-system-damaged"
	Hang           Kind = "hang"
	Crash          Kind = "crash"
)

// Note is one thing that happened, once or many times.
type Note struct {
	Time    time.Time `json:"time"`  // the last time it happened
	First   time.Time `json:"first"` // the first time in the period
	Count   int       `json:"count"`
	Kind    Kind      `json:"kind"`
	Subject string    `json:"subject,omitempty"` // a program or a device, never a path, a user or a computer name
	Text    string    `json:"text"`
	Serious bool      `json:"serious"` // the hardware or the data may be in danger
}

// ErrNotHere means that this system has no log that we can read.
var ErrNotHere = errors.New("this system has no event log that lagbox can read")

type field struct{ name, value string }

// event is what we take from one record of the log.
type event struct {
	provider string
	id       int
	time     time.Time
	data     []field
}

func (e event) get(name string) string {
	for _, f := range e.data {
		if f.name == name {
			return f.value
		}
	}
	return ""
}

// at gives the value by position, for records whose values have no names.
func (e event) at(i int) string {
	if i < len(e.data) {
		return e.data[i].value
	}
	return ""
}

// parse reads a record in the XML form that Windows gives. Most records have a
// list of Data elements; a few have their own tree below UserData, whose values
// are named here after the element and its parent, such as "Process_1/Name".
func parse(text string) (event, bool) {
	var e event
	d := xml.NewDecoder(strings.NewReader(text))
	var path []string
	var name, value string
	for {
		token, err := d.Token()
		if token == nil {
			return e, e.provider != "" && !e.time.IsZero() && errors.Is(err, io.EOF)
		}
		switch t := token.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			name, value = "", ""
			for _, a := range t.Attr {
				switch {
				case t.Name.Local == "Provider" && a.Name.Local == "Name":
					e.provider = a.Value
				case t.Name.Local == "TimeCreated" && a.Name.Local == "SystemTime":
					e.time, _ = time.Parse(time.RFC3339Nano, a.Value)
				case t.Name.Local == "Data" && a.Name.Local == "Name":
					name = a.Value
				}
			}
		case xml.CharData:
			value += string(t)
		case xml.EndElement:
			n := len(path)
			switch {
			case n == 3 && path[1] == "System" && path[2] == "EventID":
				e.id, _ = strconv.Atoi(strings.TrimSpace(value))
			case n == 3 && path[1] == "EventData" && path[2] == "Data":
				e.data = append(e.data, field{name, value})
			case n > 3 && path[1] == "UserData" && strings.TrimSpace(value) != "":
				e.data = append(e.data, field{path[n-2] + "/" + path[n-1], value})
			}
			path = path[:n-1]
			value = ""
		}
	}
}

// say is one of the sentences a note can carry.
type say int

const (
	sayTooHot say = iota
	sayHibernated
	sayBlueScreen
	sayBlueScreenNoCode
	sayButton
	sayAsleep
	sayStopped
	sayFirmware
	sayFirmwareOne
	sayFatal
	sayProcessorCorrected
	sayDeviceCorrected
	sayDeviceCorrectedOften
	sayMemoryCorrected
	sayBadBlock
	sayController
	sayPaging
	sayRetried
	sayDiskFailed
	sayReset
	sayFileSystem
	sayFileSystemDrive
	sayOutOfMemory
	sayOutOfMemoryBy
	sayGraphics
	sayNoPorts
	sayHang
	sayCrash
)

// sentences holds every text a note can have, so that they can be translated.
// "A disk" and "Disk 1" are told apart in diskName.
var sentences = map[say]struct {
	kind Kind
	text string
}{
	sayTooHot:               {TooHot, "The computer overheated and switched itself off."},
	sayHibernated:           {TooHot, "The computer overheated and went into hibernation to protect itself."},
	sayBlueScreen:           {BlueScreen, "Windows crashed with a blue screen (code %s)."},
	sayBlueScreenNoCode:     {BlueScreen, "Windows crashed with a blue screen."},
	sayButton:               {SuddenStop, "The computer was switched off by holding the power button, probably because it no longer responded."},
	sayAsleep:               {SuddenStop, "The computer stopped unexpectedly while going to sleep or waking up."},
	sayStopped:              {SuddenStop, "The computer stopped unexpectedly, and the log could not tell whether the power was cut, the computer froze or it got too hot."},
	sayFirmware:             {Firmware, "The firmware limited the processor for %d seconds, usually because of heat or a weak power supply."},
	sayFirmwareOne:          {Firmware, "The firmware limited the processor for 1 second, usually because of heat or a weak power supply."},
	sayFatal:                {HardwareError, "The hardware reported an error that it could not recover from."},
	sayProcessorCorrected:   {HardwareError, "The processor made an error, which was corrected."},
	sayDeviceCorrected:      {HardwareError, "A part inside the computer had a connection error, which was corrected."},
	sayDeviceCorrectedOften: {HardwareError, "A part inside the computer had so many connection errors that they may have caused stuttering."},
	sayMemoryCorrected:      {MemoryError, "The memory made an error, which was corrected. This can be a sign that the memory is failing."},
	sayBadBlock:             {DiskError, "%s had a damaged spot."},
	sayController:           {DiskError, "%s had a problem with the part that controls it."},
	sayPaging:               {DiskError, "%s had an error while memory was being moved to or from it."},
	sayRetried:              {DiskError, "%s was so slow to respond that a request had to be repeated."},
	sayDiskFailed:           {DiskError, "%s failed a request because of a hardware error."},
	sayReset:                {DiskError, "A drive stopped responding and had to be reset."},
	sayFileSystem:           {FileSystemHarm, "Windows found damage in the way files are stored on a drive."},
	sayFileSystemDrive:      {FileSystemHarm, "Windows found damage in the way files are stored on drive %s."},
	sayOutOfMemory:          {OutOfMemory, "Windows almost ran out of memory, even counting the extra space on the disk."},
	sayOutOfMemoryBy:        {OutOfMemory, "Windows almost ran out of memory, and %s was using the most."},
	sayGraphics:             {GraphicsReset, "The graphics driver stopped working and was restarted."},
	sayNoPorts:              {NoPorts, "Windows had no free network port left for a moment, so new connections failed."},
	sayHang:                 {Hang, "%s stopped responding %d times."},
	sayCrash:                {Crash, "%s crashed %d times."},
}

// Examples returns every sentence once, so that a translation can be checked.
func Examples() []string {
	var out []string
	for _, s := range sentences {
		text := strings.Replace(s.text, "%d", "340", 1)
		for _, name := range []string{"A disk", "Disk 1", "C:", "0x9F", "chrome"} {
			switch {
			case !strings.Contains(text, "%s"):
				out = append(out, text)
			case strings.HasPrefix(name, "A disk") || strings.HasPrefix(name, "Disk"):
				if s.kind == DiskError {
					out = append(out, fmt.Sprintf(text, name))
				}
			case s.kind == BlueScreen && name == "0x9F", s.kind == FileSystemHarm && name == "C:", name == "chrome" && (s.kind == Hang || s.kind == Crash || s.kind == OutOfMemory):
				out = append(out, fmt.Sprintf(text, name))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

const (
	nearby   = 10 * time.Minute // two records this close tell of the same stop
	everyday = 3                // fewer crashes or hangs of one program are normal
	often    = 5                // a disk error this frequent is not a loose cable any more
	stutter  = 20               // corrected errors of one device
	longest  = 60               // of a name from the log
)

const (
	kernelPower = "Microsoft-Windows-Kernel-Power"
	wer         = "Microsoft-Windows-WER-SystemErrorReporting"
	whea        = "Microsoft-Windows-WHEA-Logger"
	processor   = "Microsoft-Windows-Kernel-Processor-Power"
	exhaustion  = "Microsoft-Windows-Resource-Exhaustion-Detector"
)

// found is one record, translated but not yet merged with its equals.
type found struct {
	say     say
	subject string
	extra   string // goes into the sentence but is no subject
	time    time.Time
}

type group struct {
	found
	first time.Time
	count int
}

// summarize turns records into notes, newest first.
func summarize(events []event) []Note {
	var all []found
	capped := map[int64]float64{} // seconds, for each moment
	moments := map[int64]time.Time{}
	for _, e := range events {
		f := found{time: e.time}
		switch {
		case e.provider == kernelPower && e.id == 86:
			f.say = sayTooHot
		case e.provider == kernelPower && e.id == 88:
			f.say = sayHibernated
		case e.provider == kernelPower && e.id == 41:
			f.say, f.extra = stop(e, events)
		case e.provider == "EventLog" && e.id == 6008:
			if near(events, e.time, kernelPower, 41) {
				continue
			}
			f.say = sayStopped
		case e.provider == wer && e.id == 1001:
			code := bugcheck(e)
			if slices.ContainsFunc(events, func(o event) bool {
				other := number(o.get("BugcheckCode"))
				return o.provider == kernelPower && o.id == 41 && sameStop(o.time, e.time) && (other == 0 || code == "" || code == hex(other))
			}) {
				continue
			}
			f.say, f.extra = blueScreen(code)
		case e.provider == processor && e.id == 37:
			// Each core reports the same pause, so the longest one counts, not the sum.
			second := e.time.Unix()
			capped[second] = max(capped[second], float64(number(e.get("CapDurationInSeconds"))))
			if e.time.After(moments[second]) {
				moments[second] = e.time
			}
			continue
		case e.provider == whea && (e.id == 1 || e.id == 18 || e.id == 20 || e.id == 46):
			f.say = sayFatal
		case e.provider == whea && e.id == 19:
			f.say = sayProcessorCorrected
		case e.provider == whea && e.id == 47:
			f.say = sayMemoryCorrected
		case e.provider == whea && e.id == 17:
			f.say, f.subject = sayDeviceCorrected, device(e)
		case e.provider == "disk" && diskSay(e.id) != 0:
			f.say, f.subject = diskSay(e.id), diskNumber(e)
		case e.id == 129 && slices.Contains(storage, e.provider):
			f.say = sayReset
		case e.id == 55 && (e.provider == "Ntfs" || e.provider == "Microsoft-Windows-Ntfs"):
			f.say = sayFileSystem
			if d := e.get("DriveName"); drive.MatchString(d) {
				f.say, f.subject = sayFileSystemDrive, strings.ToUpper(d)
			}
		case e.provider == exhaustion && e.id == 2004:
			f.say = sayOutOfMemory
			if f.subject = program(e.get("Process_1/Name") + e.get("Process_1_Name")); f.subject != "" {
				f.say = sayOutOfMemoryBy
			}
		case e.provider == "Display" && e.id == 4101:
			f.say, f.subject = sayGraphics, program(e.at(0))
		case e.provider == "Tcpip" && (e.id == 4227 || e.id == 4231 || e.id == 4266): // the last two for TCP and for UDP
			f.say = sayNoPorts
		case e.provider == "Application Hang" && e.id == 1002:
			f.say, f.subject = sayHang, program(e.at(0))
		case e.provider == "Application Error" && e.id == 1000:
			f.say, f.subject = sayCrash, program(e.at(0))
		default:
			continue
		}
		if (f.say == sayHang || f.say == sayCrash) && f.subject == "" {
			continue
		}
		all = append(all, f)
	}

	groups := map[found]*group{}
	for _, f := range all {
		key := found{say: f.say, subject: f.subject, extra: f.extra}
		g := groups[key]
		if g == nil {
			g = &group{found: f, first: f.time}
			groups[key] = g
		}
		g.count++
		if f.time.After(g.time) {
			g.time = f.time
		}
		if f.time.Before(g.first) {
			g.first = f.time
		}
	}

	var notes []Note
	for _, g := range groups {
		if (g.say == sayHang || g.say == sayCrash) && g.count < everyday {
			continue
		}
		notes = append(notes, g.note())
	}
	if n, ok := firmwareNote(capped, moments); ok {
		notes = append(notes, n)
	}
	slices.SortFunc(notes, func(a, b Note) int {
		if c := b.Time.Compare(a.Time); c != 0 {
			return c
		}
		return strings.Compare(string(a.Kind)+a.Text+a.Subject, string(b.Kind)+b.Text+b.Subject)
	})
	return notes
}

func (g *group) note() Note {
	s := g.say
	if s == sayDeviceCorrected && g.count >= stutter {
		s = sayDeviceCorrectedOften
	}
	n := Note{Time: g.time, First: g.first, Count: g.count, Kind: sentences[s].kind, Subject: g.subject, Text: sentences[s].text}
	switch s {
	case sayBlueScreen:
		n.Text = fmt.Sprintf(n.Text, g.extra)
	case sayBadBlock, sayController, sayPaging, sayRetried, sayDiskFailed:
		n.Text = fmt.Sprintf(n.Text, diskName(g.subject))
		if g.subject != "" {
			n.Subject = diskName(g.subject)
		}
	case sayFileSystemDrive, sayOutOfMemoryBy:
		n.Text = fmt.Sprintf(n.Text, g.subject)
	case sayHang, sayCrash:
		n.Text = fmt.Sprintf(n.Text, g.subject, g.count)
	}
	switch s {
	case sayTooHot, sayHibernated, sayFatal, sayMemoryCorrected, sayBadBlock, sayDiskFailed, sayFileSystem, sayFileSystemDrive:
		n.Serious = true
	case sayController, sayPaging, sayRetried, sayReset:
		n.Serious = g.count >= often
	}
	return n
}

func firmwareNote(capped map[int64]float64, moments map[int64]time.Time) (Note, bool) {
	n := Note{Kind: Firmware}
	seconds := 0
	for second, s := range capped {
		if s == 0 {
			continue
		}
		seconds += int(s)
		n.Count++
		t := moments[second]
		if t.After(n.Time) {
			n.Time = t
		}
		if n.First.IsZero() || t.Before(n.First) {
			n.First = t
		}
	}
	switch seconds {
	case 0:
		return n, false
	case 1:
		n.Text = sentences[sayFirmwareOne].text
	default:
		n.Text = fmt.Sprintf(sentences[sayFirmware].text, seconds)
	}
	return n, true
}

// stop reads what Windows noted when it started again after it had not been
// shut down properly. It says no more than those values do.
func stop(e event, all []event) (say, string) {
	if code := number(e.get("BugcheckCode")); code != 0 {
		return blueScreen(hex(code))
	}
	for _, o := range all {
		if o.provider == wer && o.id == 1001 && sameStop(o.time, e.time) {
			return blueScreen(bugcheck(o))
		}
	}
	switch {
	case number(e.get("PowerButtonTimestamp")) != 0 || e.get("LongPowerButtonPressDetected") == "true":
		return sayButton, ""
	case number(e.get("SleepInProgress")) != 0 || e.get("SleepInProgress") == "true":
		return sayAsleep, ""
	}
	return sayStopped, ""
}

func blueScreen(code string) (say, string) {
	if code == "" {
		return sayBlueScreenNoCode, ""
	}
	return sayBlueScreen, code
}

// bugcheck takes the code from a text such as "0x0000009f (0x3, ...)".
func bugcheck(e event) string {
	first, _, _ := strings.Cut(strings.TrimSpace(e.at(0)), " ")
	if code := number(first); code != 0 {
		return hex(code)
	}
	return ""
}

func hex(code uint64) string { return fmt.Sprintf("0x%X", code) }

func number(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimSpace(s), 0, 64)
	return n
}

func sameStop(a, b time.Time) bool { return a.Sub(b).Abs() <= nearby }

func near(events []event, t time.Time, provider string, id int) bool {
	return slices.ContainsFunc(events, func(e event) bool { return e.provider == provider && e.id == id && sameStop(e.time, t) })
}

// storage holds the drivers whose record 129 means that a drive was reset.
var storage = []string{"storahci", "stornvme", "iaStorA", "iaStorAC", "iaStorAVC", "iaStorVD"}

func diskSay(id int) say {
	switch id {
	case 7:
		return sayBadBlock
	case 11:
		return sayController
	case 51:
		return sayPaging
	case 153:
		return sayRetried
	case 154:
		return sayDiskFailed
	}
	return 0
}

var (
	harddisk = regexp.MustCompile(`\\Device\\Harddisk(\d{1,3})\\`)
	drive    = regexp.MustCompile(`^[A-Za-z]:$`)
	ids      = regexp.MustCompile(`VEN_([0-9A-Fa-f]{4})&DEV_([0-9A-Fa-f]{4})`)
)

func diskNumber(e event) string {
	for _, f := range e.data {
		if m := harddisk.FindStringSubmatch(f.value); m != nil {
			return m[1]
		}
	}
	return ""
}

func diskName(number string) string {
	if number == "" {
		return "A disk"
	}
	return "Disk " + number
}

// device names a part by maker and model only: the full name of a device ends
// in something like a serial number.
func device(e event) string {
	if m := ids.FindStringSubmatch(e.get("PrimaryDeviceName")); m != nil {
		return strings.ToUpper(m[1] + ":" + m[2])
	}
	vendor, model := number(e.get("VendorID")), number(e.get("DeviceID"))
	if vendor == 0 {
		return ""
	}
	return fmt.Sprintf("%04X:%04X", vendor, model)
}

var ending = regexp.MustCompile(`(?i)\.exe(_.*)?$`)

// program keeps only the name of a program or driver, whatever the log has.
func program(file string) string {
	if i := strings.LastIndexAny(file, `\/`); i >= 0 {
		file = file[i+1:]
	}
	// Windows writes "svchost.exe_name" for a service.
	file = ending.ReplaceAllString(file, "")
	name := []rune(strings.TrimSpace(sample.Printable(file)))
	return string(name[:min(len(name), longest)])
}
