//go:build !windows

package sample

// StayInMemory would need special rights here.
func StayInMemory() bool { return false }
