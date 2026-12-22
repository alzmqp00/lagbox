package term

import (
	"strings"
	"testing"
)

func TestLinesFitTheScreen(t *testing.T) {
	for text, limit := range map[string]int{
		"Node.js 佔了 968 MB 裡的 844 MB。Linux 只好拿磁碟來頂替，速度慢了很多倍。下次再發生時，關掉它。": 30,
		"a program that nobody can stop from talking about itself":       20,
		"the program " + strings.Repeat("x", 90) + " is busy":            25,
		strings.Repeat("記", 40): 21,
	} {
		lines := Wrap(text, limit)
		for _, line := range lines {
			if Width(line) > limit+2 || strings.HasPrefix(line, "，") || strings.HasPrefix(line, "。") || strings.HasPrefix(line, " ") {
				t.Errorf("%q in %q", line, lines)
			}
		}
		if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(text, " ", "") {
			t.Errorf("something is lost: %q", lines)
		}
	}
	if got := Width("可用 a"); got != 6 {
		t.Errorf("width %d", got)
	}
}

func TestCutAndPad(t *testing.T) {
	for _, c := range []struct {
		text string
		to   int
		want string
	}{{"Node.js", 10, "Node.js"}, {"Node.js", 7, "Node.js"}, {"Node.js", 5, "Node\u2026"}, {"記憶體不足", 7, "記憶體\u2026"}, {"記憶體不足", 6, "記憶\u2026"}} {
		if got := Cut(c.text, c.to); got != c.want || Width(got) > c.to {
			t.Errorf("%q in %d is %q", c.text, c.to, got)
		}
	}
	if got := Pad("記憶", 6) + "|" + PadLeft("7", 3); got != "記憶  |  7" {
		t.Errorf("%q", got)
	}
	if Width("e\u0301") != 1 {
		t.Error("an accent takes no room")
	}
}

func TestKeys(t *testing.T) {
	for typed, want := range map[string]string{
		"q": "q", "\x1b": "esc", "\x1b[A": "up", "\x1bOB": "down", "\x1b[5~": "pgup", "\x1b[6~": "pgdn", "\x1b[H": "home", "\x1b[4~": "end",
		"\r": "enter", "\n": "enter", "\t": "tab", "\x1b[Z": "backtab", " ": "space", "\x03": "ctrl+c", "jj": "j j", "\x1b[A\x1b[A\x1b[Bq": "up up down q",
		"\x1b[200~": "", "\x1b[1;5C": "", "ü": "ü",
	} {
		if got := strings.Join(keys(typed), " "); got != want {
			t.Errorf("%q is %q, want %q", typed, got, want)
		}
	}
}

func TestWhereALineMayEnd(t *testing.T) {
	for _, line := range Wrap("Le processeur tourne à 97\u00a0% de sa vitesse\u00a0: fermez le programme", 13) {
		if strings.HasPrefix(line, "%") || strings.HasPrefix(line, ":") || strings.ContainsRune(line, '\u00a0') != (strings.Contains(line, "97") || strings.Contains(line, "vitesse")) {
			t.Errorf("%q", line)
		}
	}
	korean := "이 컴퓨터의 메모리가 부족합니다. 프로그램을 닫으세요."
	if got := strings.Join(Wrap(korean, 14), " "); got != korean {
		t.Errorf("a word was split: %q", got)
	}
}
