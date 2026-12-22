package term

import (
	"os"
	"strings"
	"unicode/utf8"
)

// Screen is a terminal that belongs to us until Close.
type Screen struct {
	restore func()
	keys    chan string
	shown   string
}

// Open takes the whole screen. What was on it comes back when it is closed.
func Open() (*Screen, error) {
	restore, err := takeOver()
	if err != nil {
		return nil, err
	}
	s := &Screen{restore: restore, keys: make(chan string, 16)}
	const otherScreen, noCursor = "\x1b[?1049h", "\x1b[?25l"
	os.Stdout.WriteString(otherScreen + noCursor)
	go func() {
		var typed [64]byte
		for {
			n, err := os.Stdin.Read(typed[:])
			if err != nil {
				close(s.keys)
				return
			}
			for _, k := range keys(string(typed[:n])) {
				s.keys <- k
			}
		}
	}()
	return s, nil
}

func (s *Screen) Close() {
	os.Stdout.WriteString("\x1b[?25h\x1b[?1049l")
	s.restore()
}

// Keys gives the names of the keys that are pressed. It is closed when nobody can press
// any more.
func (s *Screen) Keys() <-chan string { return s.keys }

// Size is the number of columns and lines.
func (s *Screen) Size() (columns, lines int) { return size() }

// Columns is the width of the terminal, or 0 when the output goes somewhere else.
func Columns() int {
	columns, _ := size()
	return columns
}

// Show replaces everything on the screen at once, so that nothing flickers.
func (s *Screen) Show(lines []string) {
	all := strings.Join(lines, "\x1b[K\r\n")
	if all == s.shown {
		return
	}
	s.shown = all
	const begin, home, clearLine, clearBelow, end = "\x1b[?2026h", "\x1b[H", "\x1b[K", "\x1b[J", "\x1b[?2026l"
	os.Stdout.WriteString(begin + home + all + clearLine + clearBelow + end)
}

// Forget makes the next Show write everything again, after the size has changed.
func (s *Screen) Forget() { s.shown = "" }

// keys turns what a terminal sends into names.
func keys(typed string) []string {
	names := map[string]string{
		"A": "up", "B": "down", "C": "right", "D": "left", "H": "home", "F": "end", "Z": "backtab",
		"1~": "home", "4~": "end", "7~": "home", "8~": "end", "5~": "pgup", "6~": "pgdn",
	}
	var out []string
	for typed != "" {
		if rest, ok := strings.CutPrefix(typed, "\x1b"); ok {
			if rest == "" || rest[0] != '[' && rest[0] != 'O' {
				out, typed = append(out, "esc"), rest
				continue
			}
			end := 1
			for end < len(rest) && (rest[end] < '@' || rest[end] > '~') {
				end++
			}
			end = min(end+1, len(rest))
			if name := names[rest[1:end]]; name != "" {
				out = append(out, name)
			}
			typed = rest[end:]
			continue
		}
		r, n := utf8.DecodeRuneInString(typed)
		typed = typed[n:]
		switch r {
		case '\r', '\n':
			out = append(out, "enter")
		case '\t':
			out = append(out, "tab")
		case ' ':
			out = append(out, "space")
		case 3:
			out = append(out, "ctrl+c")
		default:
			if r >= ' ' && r != utf8.RuneError {
				out = append(out, string(r))
			}
		}
	}
	return out
}
