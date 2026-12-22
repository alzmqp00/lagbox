// Command lagbox says in one sentence why the computer is slow.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"lagbox/internal/diagnose"
	"lagbox/internal/recorder"
	"lagbox/internal/sample"
)

const usage = `lagbox says why your computer is slow.

  lagbox              look at the next three seconds and answer
  lagbox record       keep a record of the last day, until you press Ctrl+C
  lagbox back 10m     what went wrong in the last ten minutes?
  lagbox at 14:32     what went wrong around that time?
  lagbox forget       delete the record
  lagbox startup      how to start recording whenever you log in

  -json               print the answer for programs
  -version            print the version

The record holds program names and numbers, stays on this computer, never grows
past 20 MB, and is here:
  %s
`

// version is set when a release is built.
var version = "development"

func main() {
	restore := openScreen()
	if len(os.Args) == 1 && startedByDoubleClick() {
		folder, _ := recorder.Folder() // without one it still looks, but cannot remember
		stay(os.Stdin, os.Stdout, folder)
		return
	}
	err := run(os.Args[1:], os.Stdout)
	restore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lagbox:", err)
		os.Exit(1)
	}
}

// stay is for people who do not use a terminal: a window of its own that answers,
// remembers what happens from then on, and says what it was when somebody comes back
// after a lag and presses Enter. Closing the window ends it.
func stay(in io.Reader, w io.Writer, folder string, args ...string) {
	keys := bufio.NewReader(in)
	stop := make(chan os.Signal)
	defer close(stop)
	remembers := folder != ""
	if remembers {
		go record(io.Discard, folder, stop) // another window may be recording already, which is just as good
	}
	since := time.Now()
	answer := func() error { return run(args, w) }
	for {
		if err := answer(); err != nil {
			fmt.Fprintln(w, "\n  lagbox:", err)
		}
		hint := "Press Enter to look again, or close this window."
		if remembers {
			hint = "Leave this window open. After the next lag, press Enter, and I will say what it was."
		}
		fmt.Fprintf(w, "  %s\n", faint(hint))
		if _, err := keys.ReadString('\n'); err != nil {
			return
		}
		from, to := since, time.Now()
		since = to
		answer = func() error { return run(args, w) }
		if seen, err := recorder.Between(folder, from, to); remembers && err == nil && felt(diagnose.Episodes(seen, sample.System)) {
			answer = func() error { return look(w, folder, from, to, false) }
		}
	}
}

// felt tells whether something happened that a person will have noticed.
func felt(found []diagnose.Episode) bool {
	return slices.ContainsFunc(found, func(e diagnose.Episode) bool { return !e.Verdict.Mild })
}

func run(args []string, w io.Writer) error {
	folder, noFolder := recorder.Folder() // only some commands need it
	if noFolder != nil {
		folder = noFolder.Error()
	}
	flags := flag.NewFlagSet("lagbox", flag.ContinueOnError)
	flags.SetOutput(w)
	flags.Usage = func() { fmt.Fprintf(w, usage, folder) }
	asJSON := flags.Bool("json", false, "")
	showVersion := flags.Bool("version", false, "")
	seconds := flags.Int("seconds", 3, "")
	var words []string
	for { // flags may come before or after the command
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if flags.NArg() == 0 {
			break
		}
		words, args = append(words, flags.Arg(0)), flags.Args()[1:]
	}
	if *showVersion {
		fmt.Fprintln(w, "lagbox", version)
		return nil
	}
	command, rest := "", words
	if len(words) > 0 {
		command, rest = words[0], words[1:]
	}
	argument := strings.Join(rest, " ")
	if noFolder != nil && slices.Contains([]string{"record", "back", "at", "forget"}, command) {
		return noFolder
	}
	switch command {
	case "":
		return now(w, *seconds, *asJSON)
	case "record":
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		return record(w, folder, stop)
	case "back":
		if argument == "" {
			argument = "10m"
		}
		span, err := time.ParseDuration(argument)
		if err != nil || span <= 0 {
			return fmt.Errorf("%q is not a time span; try 10m or 2h", argument)
		}
		to := time.Now()
		return look(w, folder, to.Add(-span), to, *asJSON)
	case "at":
		moment, err := clock(argument, time.Now())
		if err != nil {
			return err
		}
		return look(w, folder, moment.Add(-90*time.Second), moment.Add(150*time.Second), *asJSON)
	case "forget":
		n, err := recorder.Forget(folder)
		if err == recorder.ErrRecording {
			return errors.New("the recorder is running; stop it with Ctrl+C or close its window, then try again")
		}
		if err == nil && n == 0 {
			fmt.Fprintln(w, "There was nothing to delete.")
		} else if err == nil {
			fmt.Fprintln(w, "The record is deleted.")
		}
		return err
	case "startup":
		path, err := os.Executable()
		if err != nil {
			return err
		}
		text, err := startup(sample.System, path)
		fmt.Fprint(w, text)
		return err
	case "help":
		flags.Usage()
		return nil
	}
	return fmt.Errorf("I do not know %q; try lagbox help", command)
}

// clock finds the last time that a clock showed this.
func clock(text string, now time.Time) (time.Time, error) {
	t, err := time.ParseInLocation("15:04", text, now.Location())
	if err != nil {
		return t, fmt.Errorf("%q is not a time; try 14:32", text)
	}
	t = time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if t.After(now) {
		t = t.AddDate(0, 0, -1)
	}
	return t, nil
}

const every = 5 * time.Second

func record(w io.Writer, folder string, stop <-chan os.Signal) error {
	box, err := recorder.Open(folder)
	if err != nil {
		return err
	}
	defer box.Close()
	r, err := sample.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	fmt.Fprintln(w, "Recording. When something lags, open another window and run: lagbox back 10m")
	tick := time.NewTicker(every)
	defer tick.Stop()
	complained := false
	for {
		select {
		case <-stop:
			return nil
		case <-tick.C:
			s, err := r.Read()
			if err == nil {
				err = box.Add(s)
			}
			// A full disk must not end the recording: that is a moment to remember.
			if err != nil && !complained {
				fmt.Fprintln(w, "I could not record this moment, but I keep trying:", err)
			}
			complained = err != nil
		}
	}
}

func look(w io.Writer, folder string, from, to time.Time, asJSON bool) error {
	seen, err := recorder.Between(folder, from, to)
	if err != nil {
		return err
	}
	found := diagnose.Episodes(seen, sample.System)
	if asJSON {
		if found == nil {
			found = []diagnose.Episode{}
		}
		return encode(w, found)
	}
	if len(seen) == 0 {
		fmt.Fprint(w, "\n  I have no record of that time.\n\n  Leave `lagbox record` running, and the next lag will not get away.\n\n")
		return nil
	}
	if len(found) == 0 {
		hidden := "the network, the graphics card or the program itself"
		if seen[len(seen)-1].GPU > 0 {
			hidden = "the network or the program itself"
		}
		fmt.Fprintf(w, "\n  Nothing was overloaded between %s and %s.\n\n", hour(seen[0].Time), hour(seen[len(seen)-1].Time))
		for _, line := range wrap("If something felt slow, it may have been "+hidden+". I cannot see those.", 68) {
			fmt.Fprintf(w, "  %s\n", line)
		}
		fmt.Fprintln(w)
		return nil
	}
	worst := found[0]
	fmt.Fprintf(w, "\n  %s, for %s\n", hour(worst.From), lasting(worst.To.Sub(worst.From)))
	print(w, []diagnose.Verdict{worst.Verdict})
	for _, e := range found[1:min(len(found), 5)] {
		fmt.Fprintf(w, "  %s   %s\n", hour(e.From), e.Verdict.Headline)
	}
	if len(found) > 1 {
		fmt.Fprintln(w)
	}
	return nil
}

func hour(t time.Time) string { return t.Local().Format("15:04") }

func lasting(d time.Duration) string {
	switch {
	case d < 90*time.Second:
		return fmt.Sprintf("%.0f seconds", d.Round(5*time.Second).Seconds())
	case d < 90*time.Minute:
		return fmt.Sprintf("%.0f minutes", d.Minutes())
	default:
		return fmt.Sprintf("%.0f hours", d.Hours())
	}
}

func encode(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

func now(w io.Writer, seconds int, asJSON bool) error {
	r, err := sample.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	seconds = max(seconds, 1)
	if styled && !asJSON {
		fmt.Fprint(w, faint(fmt.Sprintf("\n  Looking at this computer for %d seconds", seconds)))
	}
	var seen []sample.Snapshot
	for range seconds {
		time.Sleep(time.Second)
		s, err := r.Read()
		if err != nil {
			return err
		}
		seen = append(seen, s)
	}
	if styled && !asJSON {
		fmt.Fprint(w, "\r\x1b[2K\x1b[1A") // the answer takes the place of that line
	}
	verdicts := diagnose.Explain(seen, sample.System)
	if asJSON {
		return encode(w, verdicts)
	}
	print(w, verdicts)
	return nil
}

func print(w io.Writer, verdicts []diagnose.Verdict) {
	v := verdicts[0]
	fmt.Fprintf(w, "\n  %s\n\n", bold(v.Headline))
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
		line := fmt.Sprintf("%-*s   %s", name, f.Name, f.Value)
		if f.Normal != "" {
			line = fmt.Sprintf("%-*s   %-*s   ", name, f.Name, value, f.Value) + faint("normal: "+f.Normal)
		}
		fmt.Fprintf(w, "  %s\n", line)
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
