package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The README promises that lagbox cannot use the network, cannot start other
// programs and contains nobody else's code. This is where the promise is kept.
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
			if standard == "false" && !strings.HasPrefix(name, "lagbox/") {
				t.Errorf("%s: %s is not our code", system, name)
			}
		}
	}
}
