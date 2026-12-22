//go:build !windows

package window

import "errors"

// Run is only there on Windows so far.
func Run(folder, version string, hidden bool) error {
	return errors.New("the window exists only on Windows; use the commands here")
}
