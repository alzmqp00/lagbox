package sample

import "testing"

func TestDisplay(t *testing.T) {
	for file, want := range map[string]string{
		"chrome.exe": "Chrome", "MsMpEng.exe": "Windows antivirus", "Isolated Web Co": "Firefox", "my tool.EXE": "my tool", "": "", "cut\xc3": "cut",
		"evil\x1b[2J\x1b]0;hi\x07\u202egpj.exe": "evil[2J]0;higpj", // a program may choose its own name, but not our screen
	} {
		if got := display(file); got != want {
			t.Errorf("display(%q) = %q, want %q", file, got, want)
		}
	}
	if !PartOfSystem("Windows Update") || !PartOfSystem("Linux desktop") || !PartOfSystem("macOS Finder") || PartOfSystem("Chrome") {
		t.Error("PartOfSystem")
	}
}
