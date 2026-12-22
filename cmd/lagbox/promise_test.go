package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The README promises that lagbox does not use the network, does not start or stop
// other programs and contains nobody else's code. This is where that is checked.
func TestPromises(t *testing.T) {
	for _, system := range []string{"windows", "linux", "darwin"} {
		list := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}} {{.Standard}}", ".")
		list.Env = append(list.Environ(), "GOOS="+system, "CGO_ENABLED=0")
		out, err := list.Output()
		if err != nil {
			t.Fatalf("%s: %v", system, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			name, standard, _ := strings.Cut(strings.TrimSpace(line), " ")
			if name == "net" || strings.HasPrefix(name, "net/") || name == "os/exec" || name == "plugin" {
				t.Errorf("%s: %s is linked in", system, name)
			}
			if standard == "false" && !strings.HasPrefix(name, "github.com/alzmqp00/lagbox/") {
				t.Errorf("%s: %s is not our code", system, name)
			}
		}
	}
}

// The packages os and syscall could do these things too, so our own code must not
// ask them to.
func TestOurCodeOnlyLooks(t *testing.T) {
	forbidden := regexp.MustCompile(`(?i)StartProcess|ShellExecute|WinExec|ForkExec|syscall\.Exec|CreateProcess|TerminateProcess|OpenProcess|\.Kill\(|syscall\.(Socket|Connect|Bind|Send)|ws2_32|winhttp|wininet`)
	files := 0
	for _, folder := range []string{".", "../../internal"} {
		err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files++
			code, err := os.ReadFile(path)
			if found := forbidden.Find(code); found != nil {
				t.Errorf("%s uses %s", path, found)
			}
			if strings.Contains(string(code), "PhysicalDrive") && !strings.Contains(string(code), "CreateFile(name, noAccess,") {
				t.Errorf("%s opens a disk with more rights than none", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 8 {
		t.Errorf("looked at only %d files", files)
	}
}
