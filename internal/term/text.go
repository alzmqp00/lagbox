// Package term is about terminals: how much room a text takes, which key was pressed, and
// how to have the whole screen for a while.
package term

import (
	"strings"
	"unicode"
)

// Width is the space that a text takes on a screen. Chinese characters take two places.
func Width(text string) int {
	n := 0
	for _, r := range text {
		n += cells(r)
	}
	return n
}

func cells(r rune) int {
	switch {
	case unicode.Is(unicode.Mn, r): // an accent that sits on the letter before
		return 0
	case wide(r):
		return 2
	}
	return 1
}

func wide(r rune) bool { return r >= 0x2e80 && r <= 0xffef || r >= 0x20000 }

// Wrap breaks a text into lines, between words or between Chinese characters.
func Wrap(text string, limit int) []string {
	var lines []string
	line, used := "", 0
	add := func(word string, space bool) {
		if space && line != "" {
			word = " " + word
		}
		if line != "" && used+Width(word) > limit {
			lines = append(lines, line)
			line, used, word = "", 0, strings.TrimLeft(word, " ")
		}
		line, used = line+word, used+Width(word)
	}
	for _, word := range strings.Fields(text) {
		space, narrow := true, ""
		for _, r := range word {
			if !wide(r) {
				narrow += string(r)
				continue
			}
			if narrow != "" {
				add(narrow, space)
				space, narrow = false, ""
			}
			if strings.ContainsRune("，。、；：）！？", r) && line != "" {
				line, used = line+string(r), used+2 // these never begin a line
			} else {
				add(string(r), space)
			}
			space = false
		}
		if narrow != "" {
			add(narrow, space)
		}
	}
	return append(lines, line)
}

// Pad fills a text with spaces.
func Pad(text string, to int) string {
	return text + strings.Repeat(" ", max(to-Width(text), 0))
}

// PadLeft moves a text, usually a number, to the right.
func PadLeft(text string, to int) string {
	return strings.Repeat(" ", max(to-Width(text), 0)) + text
}

// Cut shortens a text that is too long, and says so with three dots in one place.
func Cut(text string, to int) string {
	if Width(text) <= to {
		return text
	}
	n := 0
	for i, r := range text {
		if n += cells(r); n > to-1 {
			return text[:i] + "\u2026"
		}
	}
	return text
}
