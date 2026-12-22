package speak

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alzmqp00/lagbox/internal/notes"
)

// TestRead prints everything that lagbox can say in one language next to the English, for
// somebody who wants to read all of it: LAGBOX_READ=de go test -count 1 -run Read ./internal/speak
func TestRead(t *testing.T) {
	tag := os.Getenv("LAGBOX_READ")
	if tag == "" {
		t.Skip("no language was asked for")
	}
	l, err := Choose(tag)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	say := func(kind, english, other string) {
		if key := kind + english; english != "" && !seen[key] {
			seen[key] = true
			fmt.Printf("%s\n  en  %s\n  %s  %s\n", kind, strings.ReplaceAll(english, "\n", "\n      "), tag, strings.ReplaceAll(other, "\n", "\n      "))
		}
	}
	for _, v := range everything() {
		say("headline", v.Headline, l.Sentence(v.Headline))
		say("reason", v.Because, l.Sentence(v.Because))
		say("advice", v.Advice, l.Sentence(v.Advice))
		for _, f := range v.Facts {
			o := l.Fact(f)
			say("measurement", f.Name+" | "+f.Value+" | "+f.Normal, o.Name+" | "+o.Value+" | "+o.Normal)
		}
	}
	for _, n := range notes.Examples() {
		say("event in the Windows log", n, l.Sentence(n))
	}
	for _, english := range slices.Sorted(maps.Keys(l.names)) {
		say("name", english, l.names[english])
	}
	for _, english := range slices.Sorted(maps.Keys(l.words)) {
		say("text of the window or the terminal", english, l.words[english])
	}
	say("help", usage, l.usage)
}
