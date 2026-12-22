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

// The libraries of a system can do far more than lagbox needs, also use the network. So
// this lists what it may open, and on macOS every single function that it may look up.
func TestOnlyKnownLibraries(t *testing.T) {
	allowed := map[string]bool{}
	for _, name := range strings.Fields(`kernel32.dll ntdll.dll user32.dll gdi32.dll shell32.dll comctl32.dll dwmapi.dll uxtheme.dll advapi32.dll pdh.dll powrprof.dll wevtapi.dll iphlpapi.dll
		/usr/lib/libSystem.B.dylib /System/Library/Frameworks/CoreFoundation.framework/CoreFoundation /System/Library/Frameworks/IOKit.framework/IOKit
		mach_host_self host_statistics host_statistics64 notify_register_check notify_get_state clock_gettime_nsec_np
		CFRelease CFGetTypeID CFNumberGetTypeID CFDictionaryGetTypeID CFNumberGetValue CFDictionaryGetValue CFStringCreateWithCString
		IOServiceMatching IOServiceGetMatchingServices IOIteratorNext IOObjectRelease IORegistryEntryCreateCFProperty IORegistryEntryGetRegistryEntryID`) {
		allowed[name] = true
	}
	asks := regexp.MustCompile(`(?:NewLazyDLL|openLibrary|\.find)\((?:\w+\()?"([^"]+)"`)
	any := regexp.MustCompile(`(?:NewLazyDLL|openLibrary|\.find|LoadLibrary\w*)\(`)
	seen := map[string]bool{}
	bound := regexp.MustCompile(`(?m)^//go:cgo_import_dynamic \S+ (\S+) "([^"]+)"`) // before the program starts
	look := func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		code, err := os.ReadFile(path)
		for _, m := range bound.FindAllStringSubmatch(string(code), -1) {
			if m[1] != "dlopen" && m[1] != "dlsym" || !allowed[m[2]] {
				t.Errorf("%s is bound to %s of %s", path, m[1], m[2])
			}
		}
		for _, m := range asks.FindAllStringSubmatch(string(code), -1) {
			if seen[m[1]] = true; !allowed[m[1]] {
				t.Errorf("%s asks for %s", path, m[1])
			}
		}
		for _, line := range strings.Split(string(code), "\n") {
			if !strings.Contains(line, "func ") && len(any.FindAllString(line, -1)) != len(asks.FindAllString(line, -1)) {
				t.Errorf("%s: nobody can see which library this is: %s", path, strings.TrimSpace(line))
			}
		}
		return err
	}
	for _, folder := range []string{"../../internal", "."} {
		if err := filepath.WalkDir(folder, look); err != nil {
			t.Fatal(err)
		}
	}
	for name := range allowed {
		if !seen[name] {
			t.Errorf("nobody needs %s any more", name)
		}
	}
}
