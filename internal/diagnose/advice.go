package diagnose

import (
	"fmt"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// closeIt keeps us from telling somebody to close a part of the operating system, or
// what protects it.
func closeIt(name, advice string) string {
	if sample.Antivirus(name) {
		return "Do not close it, because it protects your computer. It usually finishes by itself; if it does not, restart the computer."
	}
	if sample.PartOfSystem(name) {
		return "Do not close it, because it is part of the system. It usually finishes by itself; if it does not, restart the computer."
	}
	return advice
}

// giveBack says how to get back the memory of a program.
func giveBack(p *sample.Program, n uint64, system string) string {
	if p.Name == "WSL" { // it has no window that could be closed
		return fmt.Sprintf("Save your work in WSL, then run wsl --shutdown in a terminal. That gives back up to %s and also stops Docker.", Bytes(n))
	}
	what, tabs := p.Name, ""
	if sample.Browser(p.Name) {
		what += " or some of its tabs"
		if tabs = eachTab(p.Name, system); tabs != "" {
			tabs = " " + tabs + "."
		}
	}
	return closeIt(p.Name, fmt.Sprintf("Close %s. That gives back up to %s.%s", what, Bytes(n), tabs))
}

// calmDown is for a program that keeps the processor busy. In a browser that is nearly
// always one page, and there is no need to close the others.
func calmDown(name, system, otherwise string) string {
	if tabs := eachTab(name, system); tabs != "" {
		return tabs + ", and close the busiest one."
	}
	return closeIt(name, otherwise)
}

// eachTab names the task manager inside a browser. The key is the one that the makers of
// these browsers describe for Windows and Linux; on macOS there is none.
func eachTab(name, system string) string {
	switch name {
	case "Chrome", "Chromium", "Edge", "Brave", "Vivaldi", "Firefox":
		if system != "macOS" {
			return fmt.Sprintf("Press Shift+Esc in %s to see what each tab uses", name)
		}
	}
	return ""
}
