package sample

import (
	"strings"
	"testing"
)

func TestDisplay(t *testing.T) {
	for file, want := range map[string]string{
		"chrome.exe": "Chrome", "MsMpEng.exe": "Windows antivirus", "Isolated Web Co": "Firefox", "my tool.EXE": "my tool", "": "", "cut\xc3": "cut", strings.Repeat("x", 255) + ".exe": strings.Repeat("x", 59) + "…",
		"evil\x1b[2J\x1b]0;hi\x07\u202egpj.exe": "evil[2J]0;higpj", // a program may choose its own name, but not our screen
	} {
		if got := display(file); got != want {
			t.Errorf("display(%q) = %q, want %q", file, got, want)
		}
	}
	if !PartOfSystem("Windows Update") || !PartOfSystem("Linux desktop") || !PartOfSystem("macOS Finder") || PartOfSystem("Chrome") {
		t.Error("PartOfSystem")
	}
	if !Antivirus(display("MsMpEng.exe")) || !Antivirus(display("avp.exe")) || Antivirus("Windows Search") || Antivirus("Chrome") {
		t.Error("Antivirus")
	}
	for file, name := range friendly {
		if file != strings.ToLower(file) {
			t.Errorf("%q (%s) is never found, because of its capital letters", file, name)
		}
	}
}

func TestNobodyIsTakenForWindows(t *testing.T) {
	for file, want := range map[string]string{"Windows antivirus.exe": `"Windows antivirus"`, "Norton.exe": "Norton", "Malwarebytes.exe": "Malwarebytes", "Windows Kits.exe": "Windows Kits", "Linux desktop": `"Linux desktop"`, "MsMpEng.exe": "Windows antivirus", "norton viewer.exe": "norton viewer"} {
		if got := display(file); got != want {
			t.Errorf("%s: %s", file, got)
		}
	}
	if Antivirus(display("Windows antivirus.exe")) {
		t.Error("protected because of its name")
	}
}
