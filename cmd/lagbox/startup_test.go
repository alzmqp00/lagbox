package main

import (
	"strings"
	"testing"
)

// Folder names may contain quotes, and what we print is going to be run.
func TestStartupQuotesThePath(t *testing.T) {
	for _, c := range []struct{ system, path, want string }{
		{"Windows", `C:\Users\O'Brien\lagbox.exe`, `$s.TargetPath = 'C:\Users\O''Brien\lagbox.exe'`},
		{"Linux", `/home/a "b"/100%/$HOME/lagbox`, `ExecStart="/home/a \"b\"/100%%/$$HOME/lagbox" record`},
		{"macOS", `/Users/a&b/<x>/lagbox`, `<string>/Users/a&amp;b/&lt;x&gt;/lagbox</string>`},
	} {
		if got := startup(c.system, c.path); !strings.Contains(got, c.want) || !strings.Contains(got, "To undo it") {
			t.Errorf("%s:\n%s", c.system, got)
		}
	}
}
