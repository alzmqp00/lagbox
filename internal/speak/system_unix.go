//go:build linux || darwin

package speak

import "os"

// system is the language that programs in a terminal are asked to use.
func system() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	return "en"
}
