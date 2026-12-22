package diagnose

import (
	"strings"
	"testing"

	"github.com/alzmqp00/lagbox/internal/sample"
)

func TestTheAntivirusChecksFiles(t *testing.T) {
	const guard = "Windows antivirus"
	add := func(p ...sample.Program) func(*sample.Snapshot) {
		return func(s *sample.Snapshot) { s.Programs = append(s.Programs, p...) }
	}
	for _, c := range []struct {
		name     string
		cores    int
		cpu      float64
		programs []sample.Program
		cause    Cause
		mild     bool
		says     string
	}{
		// The numbers of the first four were measured.
		{"copying small files", 16, 0.69, []sample.Program{{Name: guard, CPU: 9.7, Peak: 0.56, Requests: 17000}, {Name: "cp", CPU: 0.9, Peak: 0.8, Requests: 67083}}, Scanning, false, "the files that cp uses"},
		{"compiling with cores to spare", 16, 0.75, []sample.Program{{Name: guard, CPU: 3.4, Peak: 0.3, Requests: 13745}, {Name: "Go compiler", CPU: 5.9, Requests: 1366, By: "Go"}, {Name: "Go", CPU: 0.6, Requests: 12026}}, Scanning, true, "the files that Go uses"},
		{"compiling on every core", 16, 0.97, []sample.Program{{Name: guard, CPU: 3.6, Peak: 0.3, Requests: 15395}, {Name: "Go compiler", CPU: 10.4, Requests: 715}, {Name: "Go", CPU: 0.6, Requests: 13056}}, Program, false, "Let Go finish, and the checks end"},
		{"somebody else is stuck on one core", 16, 0.2, []sample.Program{{Name: guard, CPU: 1.4, Requests: 9000}, {Name: "Go", CPU: 0.3, Requests: 8000}, {Name: "solver", CPU: 1, Peak: 0.99, Full: 1}}, OneCore, false, "solver is using a full processor core"},
		{"the one that copies is busy with that", 16, 0.2, []sample.Program{{Name: guard, CPU: 1.4, Requests: 9000}, {Name: "cp", CPU: 0.95, Peak: 0.95, Requests: 30000}}, Scanning, true, "the files that cp uses"},
		{"at rest", 16, 0.03, []sample.Program{{Name: guard, CPU: 0.2, Requests: 1112}, {Name: "Claude", CPU: 0.1, Requests: 2645}}, NoReason, false, ""},
		{"nobody stands out", 8, 0.4, []sample.Program{{Name: guard, CPU: 2.5}, {Name: "a", Requests: 9000}, {Name: "b", Requests: 6000}}, Scanning, false, "is checking files"},
		{"a scan of its own", 8, 0.3, []sample.Program{{Name: guard, CPU: 1.5, Read: 5e7, Requests: 5000}}, Scanning, true, "is checking files"},
		{"on a small computer it takes everything", 4, 0.98, []sample.Program{{Name: guard, CPU: 3.1, Requests: 9000}, {Name: "Node.js", CPU: 0.6, Requests: 22000}}, Program, false, "It is checking the files that Node.js uses"},
		{"of another maker", 8, 0.5, []sample.Program{{Name: "Kaspersky", CPU: 3}, {Name: "7-Zip", CPU: 0.4, Requests: 20000}}, Scanning, false, "Kaspersky is checking the files that 7-Zip uses"},
	} {
		got := Explain(with(func(s *sample.Snapshot) { s.Cores, s.CPU = c.cores, c.cpu }, add(c.programs...)), "Windows")
		v := got[0]
		all := ""
		for _, v := range got {
			all += v.Headline + " " + v.Because + " " + v.Advice + "\n"
			if sample.Antivirus(v.Culprit) && strings.Contains(v.Advice, "lose it.") {
				t.Errorf("%s: somebody is told to close the antivirus: %s", c.name, v.Advice)
			}
		}
		if v.Cause != c.cause || v.Cause == Scanning && v.Mild != c.mild || !strings.Contains(all, c.says) {
			t.Errorf("%s: %s, mild %v\n%s", c.name, v.Cause, v.Mild, all)
		}
		if strings.Contains(all, "Dev Drive") != (strings.Contains(all, guard) && strings.Contains(all, "uses.")) {
			t.Errorf("%s: a Dev Drive helps only with the antivirus of Windows and with files that somebody uses\n%s", c.name, all)
		}
	}
}

func TestWhoStartedIt(t *testing.T) {
	busy := func(name, by string) []sample.Snapshot {
		return with(func(s *sample.Snapshot) {
			s.CPU = 0.97
			s.Programs = append(s.Programs, sample.Program{Name: name, CPU: 7.2, By: by})
		})
	}
	if v := Explain(busy("Edge WebView", "Teams"), "Windows")[0]; v.Culprit != "Edge WebView" || !strings.HasSuffix(v.Because, " The program was started by Teams.") {
		t.Errorf("%+v", v)
	}
	if v := Explain(busy("Chrome tab", ""), "Windows")[0]; strings.Contains(v.Because, "started") {
		t.Errorf("%+v", v)
	}
}
