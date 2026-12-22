package main

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
)

// The tests read English answers, on every computer.
func TestMain(m *testing.M) {
	usualLanguage = "en"
	os.Exit(m.Run())
}

func TestClockMeansTheLastTime(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 15, 0, 0, time.UTC)
	for text, want := range map[string]time.Time{"09:10": now.Add(-5 * time.Minute), "14:32": time.Date(2026, 12, 21, 14, 32, 0, 0, time.UTC)} {
		if got, err := clock(text, now); err != nil || !got.Equal(want) {
			t.Errorf("%s is %v, want %v (%v)", text, got, want, err)
		}
	}
	if _, err := clock("yesterday", now); err == nil {
		t.Error("accepted nonsense")
	}
}

func TestMistakesAreExplained(t *testing.T) {
	for _, args := range [][]string{{"bakc"}, {"back", "soon"}, {"back", "-5m"}, {"back", "0"}, {"at", "25:99"}, {"record", "now"}, {"events", "all"}, {"-json", "startup", "x"}, {"-foo"}} {
		if err := run(args, &strings.Builder{}); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	var out strings.Builder
	if err := run([]string{"help"}, &out); err != nil || !strings.Contains(out.String(), "lagbox back 10m") {
		t.Error(err, out.String())
	}
}

func TestDurationsReadWell(t *testing.T) {
	for d, want := range map[time.Duration]string{42 * time.Second: "40 seconds", 4 * time.Minute: "4 minutes", 3 * time.Hour: "3 hours"} {
		if got := lasting(d); got != want {
			t.Errorf("%v is %q, want %q", d, got, want)
		}
	}
}

func TestTheWordsAreTheSameWithoutAScreen(t *testing.T) {
	verdict := []diagnose.Verdict{{Headline: "Your disk cannot keep up.", Because: "b", Advice: "a", Facts: []diagnose.Fact{{Name: "disk busy", Value: "99%", Normal: "under 50%"}, {Name: "x", Value: "y"}}}}
	show := func(on bool) string {
		styled = on
		defer func() { styled = false }()
		var out strings.Builder
		print(&out, verdict)
		return out.String()
	}
	plain, decorated := show(false), show(true)
	if strings.Contains(plain, "\x1b") || !strings.Contains(decorated, "\x1b[1mYour disk") {
		t.Errorf("%q and %q", plain, decorated)
	}
	if codes := regexp.MustCompile(`\x1b\[\d*m`); codes.ReplaceAllString(decorated, "") != plain {
		t.Errorf("%q differs from %q", decorated, plain)
	}
}

func TestLanguageIsRemembered(t *testing.T) {
	t.Setenv("LocalAppData", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	usualLanguage = ""
	defer func() { usualLanguage = "en" }()
	for _, c := range []struct{ language, help string }{{"zh-TW", "電腦"}, {"en", "why a computer is slow"}} {
		var out strings.Builder
		if err := run([]string{"language", c.language}, &out); err != nil {
			t.Fatal(err)
		}
		usualLanguage = ""
		out.Reset()
		if err := run([]string{"help"}, &out); err != nil || !strings.Contains(out.String(), c.help) {
			t.Errorf("%s: %v\n%s", c.language, err, out.String())
		}
		usualLanguage = ""
	}
	if err := run([]string{"language", "tlh"}, io.Discard); err == nil {
		t.Error("speaks Klingon")
	}
}

// A damaged file, or one of a newer lagbox, must not make every command fail.
func TestSettingsWithALanguageThatNobodyKnows(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"LOCALAPPDATA", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(name, folder)
	}
	where, err := recorder.Folder()
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Save(where, settings.Settings{Language: "tlh"}); err != nil {
		t.Fatal(err)
	}
	old := usualLanguage
	usualLanguage = ""
	defer func() { usualLanguage = old }()
	var out strings.Builder
	if err := run([]string{"-version"}, &out); err != nil || !strings.Contains(out.String(), "lagbox") {
		t.Errorf("%q, %v", out.String(), err)
	}
	usualLanguage = ""
	if err := run([]string{"-version", "-lang", "tlh"}, &out); err == nil {
		t.Error("speaks Klingon when it is asked to")
	}
}

func TestStartedAtLogin(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\Users\ä\AppData\Roaming\Microsoft\Windows\Start Menu\Programs\Startup\lagbox.exe - Shortcut.lnk`: true,
		`C:\ProgramData\Microsoft\Windows\Start Menu\Programs\StartUp\lagbox.lnk`:                            true,
		`C:\Users\ä\Desktop\lagbox.lnk`: false, "": false,
	} {
		if got := inStartupFolder(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestTimeSpans(t *testing.T) {
	for text, want := range map[string]time.Duration{"10m": 10 * time.Minute, "1h30m": 90 * time.Minute, "2h": 2 * time.Hour, "1d": 24 * time.Hour, "0.5d": 12 * time.Hour, "5": 5 * time.Minute, "": 0, "d": 0, "-3": 0, "-1d": 0, "soon": 0, "NaN": 0, "Inf": 0} {
		got, ok := timeSpan(text)
		if ok != (want > 0) || ok && got != want {
			t.Errorf("%q: %v %v", text, got, ok)
		}
	}
}

// Found by a reviewer: after a night in which the computer slept, lagbox said that nothing had
// been overloaded in those nine hours.
func TestWhatWasNotRecorded(t *testing.T) {
	now := time.Now()
	at := func(ago time.Duration) sample.Snapshot { return sample.Snapshot{Time: now.Add(-ago)} }
	if got := notRecorded([]sample.Snapshot{at(10 * time.Minute), at(9 * time.Minute), at(8 * time.Minute)}, now.Add(-11*time.Minute), now.Add(-7*time.Minute)); len(got) != 0 {
		t.Error(got)
	}
	var night []sample.Snapshot
	for i := range 60 {
		night = append(night, at(9*time.Hour-time.Duration(i)*5*time.Second))
	}
	for i := range 60 {
		night = append(night, at(5*time.Minute-time.Duration(i)*5*time.Second))
	}
	got := holes(notRecorded(night, now.Add(-9*time.Hour), now))
	if want := hour(now.Add(-9*time.Hour + 295*time.Second)); !strings.HasPrefix(got, "Not recorded: "+want+"–") || strings.Contains(got, ",") {
		t.Errorf("%q, want one hole from %s", got, want)
	}
	var scattered []sample.Snapshot
	for i := range 9 {
		scattered = append(scattered, at(time.Duration(9-i)*time.Hour))
	}
	if got := holes(notRecorded(scattered, now.Add(-9*time.Hour), now)); strings.Count(got, "–") != 5 || !strings.Contains(got, "…") {
		t.Errorf("too long: %q", got)
	}
}

// story writes a record that ends now, with a snapshot every five seconds.
func story(t *testing.T, lasts time.Duration, change func(ago time.Duration, s *sample.Snapshot)) func(args ...string) string {
	t.Helper()
	folder := t.TempDir()
	box, err := recorder.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for ago := lasts; ago >= 0; ago -= 5 * time.Second {
		s := sample.Snapshot{Time: now.Add(-ago), Cores: 8, CPU: 0.1, Speed: 1, MemTotal: 16 << 30, MemFree: 8 << 30, DiskBusy: 0.01, DiskDelay: time.Millisecond, GPU: 0.01,
			Late: time.Millisecond / 2, Worst: time.Millisecond, Programs: []sample.Program{{Name: "Editor", CPU: 0.5, Memory: 1 << 30}}}
		change(ago, &s)
		if err := box.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	box.Close()
	language, _ = speak.Choose("en")
	return func(args ...string) string {
		var out strings.Builder
		span, _ := timeSpan(args[0])
		if err := past(&out, folder, now.Add(-span), now, len(args) > 1); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
}

func full(s *sample.Snapshot, program string) {
	s.CPU, s.Slower, s.Programs[0] = 1, 3, sample.Program{Name: program, CPU: 7.8, Peak: 1}
}

func TestASlowdownIsAsLongAsItWas(t *testing.T) {
	back := story(t, 3*time.Hour, func(ago time.Duration, s *sample.Snapshot) {
		if ago <= 2*time.Hour {
			full(s, "Blender")
		}
	})
	if got := back("10m"); !regexp.MustCompile(`Since .*\d\d:\d\d, for 2 hours so far`).MatchString(got) || !strings.Contains(got, "Blender is using your whole processor.") || !strings.Contains(got, "If you are waiting for Blender") {
		t.Errorf("%s", got)
	}
}

func TestLongAgoAndOver(t *testing.T) {
	back := story(t, time.Hour, func(ago time.Duration, s *sample.Snapshot) {
		if ago > 20*time.Minute && ago <= 25*time.Minute {
			full(s, "Blender")
		}
	})
	if got := back("22m"); !strings.Contains(got, ", for 5 minutes\n") || !strings.Contains(got, "Blender was using") || !strings.Contains(got, "If it happens again and you are not waiting for Blender, close it.") {
		t.Errorf("%s", got)
	}
	if got := back("10m"); !strings.Contains(got, "Nothing was overloaded") {
		t.Errorf("%s", got)
	}
}

func TestTheOrderOfEvents(t *testing.T) {
	back := story(t, 3*time.Hour, func(ago time.Duration, s *sample.Snapshot) {
		switch minutes := int(ago.Minutes()); {
		case minutes >= 60 && minutes < 150:
			full(s, "Blender")
		case minutes < 48 && minutes%4 == 0:
			full(s, "FFmpeg")
		}
	})
	got := back("3h")
	lines := regexp.MustCompile(`(?m)^  ((?:\S+ )?\d\d:\d\d)   +(.+?)   (FFmpeg .+)$`).FindAllStringSubmatch(got, -1)
	if !strings.Contains(got, ", for 1.5 hours\n") || !strings.Contains(got, "Blender was using") || len(lines) != 10 || !strings.Contains(got, "and 2 more") {
		t.Errorf("%d lines in\n%s", len(lines), got)
	}
	for i := 1; i < len(lines); i++ {
		if day := lines[i][1]; day < lines[i-1][1] && !strings.Contains(day, "00:") {
			t.Errorf("not in the order of time:\n%s", got)
		}
	}
}

func TestADyingDiskIsNeverForgotten(t *testing.T) {
	back := story(t, 10*time.Minute, func(_ time.Duration, s *sample.Snapshot) { s.Drive = &sample.Drive{Failing: "read-only"} })
	if got := back("10m"); !strings.Contains(got, "Your disk reports") || !strings.Contains(got, "Back up") {
		t.Errorf("%s", got)
	}
}

func TestSecondsAreJudgedToo(t *testing.T) {
	back := story(t, 5*time.Second, func(_ time.Duration, s *sample.Snapshot) { s.DiskBusy, s.DiskDelay = 1, 300*time.Millisecond })
	if got := back("10s"); !strings.Contains(got, "Your disk is overloaded.") {
		t.Errorf("%s", got)
	}
}

func TestAnswersForOtherPrograms(t *testing.T) {
	back := story(t, 10*time.Minute, func(ago time.Duration, s *sample.Snapshot) {
		if ago < 5*time.Minute {
			full(s, "Blender")
		}
	})
	var got struct {
		System      string
		NotRecorded []struct{ From, To time.Time }
		Episodes    []struct {
			From     time.Time
			Ongoing  bool
			Verdict  struct{ Cause, Culprit string }
			Measured struct{ CPU float64 }
		}
	}
	if err := json.Unmarshal([]byte(back("1h", "json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.System != sample.System || len(got.NotRecorded) != 1 || len(got.Episodes) != 1 || !got.Episodes[0].Ongoing || got.Episodes[0].Verdict.Culprit != "Blender" || got.Episodes[0].Measured.CPU != 1 {
		t.Errorf("%+v", got)
	}
}
