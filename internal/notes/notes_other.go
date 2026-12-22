//go:build !windows

package notes

import "time"

// Since gives what happened after a time, newest first. Only Windows is read so far.
func Since(from time.Time) ([]Note, error) { return nil, ErrNotHere }
