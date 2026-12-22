//go:build linux || darwin

package sample

import "time"

var started = time.Now()

// clock measures short times.
func clock() time.Duration { return time.Since(started) }
