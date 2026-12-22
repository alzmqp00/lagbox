//go:build linux || darwin

package main

import "os"

func startedByDoubleClick() bool { return false } // there the terminal stays open

func startedAtLogin() bool { return false } // see startup

// openScreen finds out whether a person is reading.
func openScreen() (restore func()) {
	info, err := os.Stdout.Stat()
	styled = wanted() && err == nil && info.Mode()&os.ModeCharDevice != 0
	return func() {}
}
