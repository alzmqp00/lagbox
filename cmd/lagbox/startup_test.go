package main

import (
	"strings"
	"testing"
)

// Folder names may contain quotes, and what we print is going to be run.
func TestStartupQuotesThePath(t *testing.T) {
	for _, c := range []struct{ system, path, want string }{
		{"Windows", `C:\Users\O'Brien\lagbox.exe`, `$s.TargetPath = 'C:\Users\O''Brien\lagbox.exe'`},
		{"Windows", "C:\\a\u2019; calc; \u2019\\lagbox.exe", "$s.TargetPath = 'C:\\a\u2019\u2019; calc; \u2019\u2019\\lagbox.exe'"},
		{"Linux", "/home/a b/100%/$HOME/lagbox", `ExecStart="/home/a b/100%%/$HOME/lagbox" record`},
		{"macOS", `/Users/a&b/<x>/lagbox`, `<string>/Users/a&amp;b/&lt;x&gt;/lagbox</string>`},
	} {
		if got, err := startup(c.system, c.path); err != nil || !strings.Contains(got, c.want) || !strings.Contains(got, "To undo it") {
			t.Errorf("%s: %v\n%s", c.system, err, got)
		}
	}
	for _, path := range []string{"/home/O'Brien/lagbox", `/home/a "b"/lagbox`, `/home/a\b/lagbox`} {
		if got, err := startup("Linux", path); err == nil || got != "" {
			t.Errorf("systemd refuses %s, but we printed:\n%s", path, got)
		}
	}
	for _, system := range []string{"Windows", "Linux", "macOS"} {
		if got, err := startup(system, "/home/a\nEND\nrm -rf ~\n/lagbox"); err == nil || got != "" {
			t.Errorf("%s: a line break in the path was accepted:\n%s", system, got)
		}
	}
}

func TestAPathThatSurvivesAnUpdate(t *testing.T) {
	for path, want := range map[string]string{"/home/linuxbrew/.linuxbrew/Cellar/lagbox/0.1.0/bin/lagbox": "/home/linuxbrew/.linuxbrew/bin/lagbox", "/usr/local/bin/lagbox": "/usr/local/bin/lagbox"} {
		if got := stable(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}
