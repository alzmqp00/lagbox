//go:build linux || darwin

package main

import "os"

// openScreen finds out whether a person is reading.
func openScreen() (restore func()) {
	info, err := os.Stdout.Stat()
	styled = wanted() && err == nil && info.Mode()&os.ModeCharDevice != 0
	return func() {}
}
