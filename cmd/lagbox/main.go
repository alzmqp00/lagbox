// Command lagbox says in one sentence why the computer is slow.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"lagbox/internal/diagnose"
	"lagbox/internal/sample"
)

func main() {
	asJSON := flag.Bool("json", false, "print the answer as JSON")
	seconds := flag.Int("seconds", 3, "how long to watch before answering")
	flag.Parse()
	if err := now(os.Stdout, *seconds, *asJSON); err != nil {
		fmt.Fprintln(os.Stderr, "lagbox:", err)
		os.Exit(1)
	}
}

func now(w io.Writer, seconds int, asJSON bool) error {
	r, err := sample.New()
	if err != nil {
		return err
	}
	defer r.Close()
	var seen []sample.Snapshot
	for range max(seconds, 1) {
		time.Sleep(time.Second)
		s, err := r.Read()
		if err != nil {
			return err
		}
		seen = append(seen, s)
	}
	verdicts := diagnose.Explain(seen, sample.System)
	if asJSON {
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		return e.Encode(verdicts)
	}
	print(w, verdicts)
	return nil
}

func print(w io.Writer, verdicts []diagnose.Verdict) {
	v := verdicts[0]
	fmt.Fprintf(w, "\n  %s\n\n", v.Headline)
	for _, text := range []string{v.Because, v.Advice} {
		for _, line := range wrap(text, 68) {
			fmt.Fprintf(w, "  %s\n", line)
		}
		fmt.Fprintln(w)
	}
	name, value := 0, 0
	for _, f := range v.Facts {
		name, value = max(name, len(f.Name)), max(value, len(f.Value))
	}
	for _, f := range v.Facts {
		normal := ""
		if f.Normal != "" {
			normal = "normal: " + f.Normal
		}
		fmt.Fprintf(w, "  %s\n", strings.TrimRight(fmt.Sprintf("%-*s   %-*s   %s", name, f.Name, value, f.Value, normal), " "))
	}
	for _, other := range verdicts[1:] {
		fmt.Fprintf(w, "\n  Also: %s\n", other.Headline)
	}
	fmt.Fprintln(w)
}

func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return append(lines, line)
}
