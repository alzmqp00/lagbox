package sample

import "time"

// work is not measured on macOS yet.
func work(time.Duration) time.Duration { return 0 }
