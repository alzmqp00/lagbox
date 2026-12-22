package notes

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The log of the computer that runs the test: whatever it holds, reading it
// must work, be quick and give nothing private away.
func TestRealLog(t *testing.T) {
	start := time.Now()
	notes, err := Since(start.AddDate(0, 0, -90))
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d notes in %v", len(notes), took)
	if took > patience+time.Second {
		t.Errorf("took %v", took)
	}
	computer, _ := os.Hostname()
	for i, n := range notes {
		t.Logf("%s..%s x%d %s serious=%v %q %s", n.First.Format(time.DateOnly), n.Time.Format(time.DateTime), n.Count, n.Kind, n.Serious, n.Subject, n.Text)
		for _, private := range []string{computer, os.Getenv("USERNAME")} {
			// Whole words only: a short user name is part of many other words.
			if private != "" && regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(private)+`\b`).MatchString(n.Text+" "+n.Subject) {
				t.Errorf("note %d names the computer or the user", i)
			}
		}
		if strings.ContainsAny(n.Text+n.Subject, `\/<>`) {
			t.Errorf("note %d holds a path or markup: %q", i, n.Text)
		}
		if i > 0 && n.Time.After(notes[i-1].Time) {
			t.Error("not newest first")
		}
	}
}
