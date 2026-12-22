package main

import (
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/settings"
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
	for _, args := range [][]string{{"bakc"}, {"back", "soon"}, {"back", "-5m"}, {"at", "25:99"}} {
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
