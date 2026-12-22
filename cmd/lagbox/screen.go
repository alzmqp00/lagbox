package main

import "os"

// styled is true when a person reads the answer on a screen. A file or another
// program gets the same words without any decoration.
var styled bool

func style(code, text string) string {
	if !styled {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func bold(text string) string  { return style("1", text) }
func faint(text string) string { return style("2", text) }

// wanted reports whether the person has not switched decoration off, see no-color.org.
func wanted() bool { return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" }
