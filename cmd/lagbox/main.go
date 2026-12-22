// Command lagbox says in one sentence why the computer is slow.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/live"
	"github.com/alzmqp00/lagbox/internal/look"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/term"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/window"
)

// language is what the answers are given in.
var language speak.Language

// usualLanguage is what is used when nobody asks for one: the language of the system.
var usualLanguage = ""

// version is set when a release is built. Otherwise it is the one that Go knows.
var version = "development"

func init() {
	if info, ok := debug.ReadBuildInfo(); ok && version == "development" && strings.HasPrefix(info.Main.Version, "v") {
		version = info.Main.Version
	}
}

func main() {
	restore := openScreen()
	if len(os.Args) == 1 && startedByDoubleClick() {
		os.Args = append(os.Args, "window")
		if startedAtLogin() {
			os.Args = append(os.Args, "-hidden")
		}
	}
	if sample.Translated() {
		fmt.Fprintln(os.Stderr, "lagbox: this is the file for Intel. On this Mac, lagbox-darwin-arm64 can also tell which program is busy.")
	}
	err := run(os.Args[1:], os.Stdout)
	restore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lagbox:", err)
		if folder, _ := recorder.Folder(); errors.Is(err, fs.ErrPermission) && folder != "" {
			fmt.Fprintf(os.Stderr, "        "+language.Words("This folder may belong to somebody else: %s")+"\n", folder)
		}
		os.Exit(1)
	}
}

func run(args []string, w io.Writer) error {
	folder, noFolder := recorder.Folder() // only some commands need it
	if noFolder != nil {
		folder = noFolder.Error()
	}
	flags := flag.NewFlagSet("lagbox", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // the message comes back as an error, in the language of the person
	help := false
	flags.Usage = func() { help = true } // which language is known only afterwards
	asJSON := flags.Bool("json", false, "")
	showVersion := flags.Bool("version", false, "")
	seconds := flags.Int("seconds", 3, "")
	chosen := settings.Settings{}
	if noFolder == nil {
		chosen = settings.Load(folder)
	}
	if usualLanguage == "" {
		usualLanguage = chosen.Language
	}
	lang := flags.String("lang", usualLanguage, "")
	hidden := flags.Bool("hidden", false, "") // for the start at login: only the icon next to the clock
	var words []string
	var mistake error
	for { // flags may come before or after the command
		if err := flags.Parse(args); err != nil {
			if words = []string{"help"}; !errors.Is(err, flag.ErrHelp) {
				mistake = err
			}
			break
		}
		if flags.NArg() == 0 {
			break
		}
		words, args = append(words, flags.Arg(0)), flags.Args()[1:]
	}
	var err error
	if language, err = speak.Choose(*lang); err != nil {
		asked := false
		flags.Visit(func(f *flag.Flag) { asked = asked || f.Name == "lang" })
		if asked {
			return err
		}
		language, _ = speak.Choose("") // the settings are damaged, or those of a newer lagbox
	}
	if mistake != nil {
		if name, ok := strings.CutPrefix(mistake.Error(), "flag provided but not defined: "); ok {
			return unknown(name)
		}
		return mistake
	}
	if *asJSON { // for other programs, which expect the same words everywhere
		language, _ = speak.Choose("en")
	}
	if help || len(words) > 0 && words[0] == "help" {
		usage := language.Usage()
		if sample.System != "Windows" { // these two are of no use elsewhere
			usage = regexp.MustCompile(`(?m)^  lagbox (events|window) .*\n`).ReplaceAllString(usage, "")
		}
		fmt.Fprintf(w, usage, folder)
		return nil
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
	if commands := []string{"", "events", "record", "back", "at", "forget", "window", "live", "language", "startup"}; !slices.Contains(commands, command) {
		return unknown(command)
	}
	if len(rest) > 0 && !slices.Contains([]string{"back", "at", "language"}, command) {
		return unknown(argument)
	}
	switch command {
	case "":
		return now(w, folder, *seconds, *asJSON)
	case "events":
		return logged(w, *asJSON)
	case "record":
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		return record(w, folder, stop)
	case "back":
		if argument == "" {
			argument = "10m"
		}
		span, ok := timeSpan(argument)
		if !ok {
			return fmt.Errorf(language.Words("%q is not a time span; try 10m, 2h or 1d"), argument)
		}
		to := time.Now()
		return past(w, folder, to.Add(-span), to, *asJSON)
	case "at":
		moment, err := clock(argument, time.Now())
		if err != nil {
			return err
		}
		return past(w, folder, moment.Add(-90*time.Second), moment.Add(150*time.Second), *asJSON)
	case "forget":
		n, err := recorder.Forget(folder)
		if err == recorder.ErrRecording {
			how := map[string]string{"Linux": " (systemctl --user stop lagbox)", "macOS": " (launchctl bootout gui/$(id -u)/lagbox)"}[sample.System]
			return errors.New(language.Words("the recorder is running; stop it with Ctrl+C or close its window, then try again") + how)
		}
		if err == nil && n == 0 {
			fmt.Fprintln(w, language.Words("There was nothing to delete."))
		} else if err == nil {
			fmt.Fprintln(w, language.Words("The record is deleted."))
		}
		return err
	case "window":
		if noFolder != nil {
			return noFolder
		}
		return window.Run(folder, version, *hidden)
	case "live":
		if noFolder != nil {
			return noFolder
		}
		return live.Run(folder, view.Text{Language: language}, wanted())
	case "language":
		if noFolder != nil {
			return noFolder
		}
		if argument == "" {
			for _, n := range speak.Languages() {
				mark := " "
				if n.Tag == chosen.Language {
					mark = "*"
				}
				fmt.Fprintf(w, "%s %-7s %s\n", mark, n.Tag, n.Own)
			}
			return nil
		}
		if argument == "system" {
			argument = ""
		}
		if language, err = speak.Choose(argument); err != nil {
			return err
		}
		chosen.Language = argument
		if err := settings.Save(folder, chosen); err != nil {
			return err
		}
		fmt.Fprintln(w, language.Words("lagbox now answers in English."))
		return nil
	case "startup":
		path, err := os.Executable()
		if err != nil {
			return err
		}
		text, err := startup(sample.System, stable(path))
		fmt.Fprint(w, text)
		return err
	}
	return unknown(command)
}

func unknown(word string) error {
	return fmt.Errorf(language.Words("%q is unknown; see lagbox help"), word)
}

// timeSpan reads what people write: 90m, 2h, 1d, and a bare number for minutes.
func timeSpan(text string) (time.Duration, bool) {
	unit := time.Minute
	number, days := strings.CutSuffix(text, "d")
	if days {
		unit = 24 * time.Hour
	}
	if n, err := strconv.ParseFloat(number, 64); err == nil {
		return time.Duration(n * float64(unit)), n > 0 && n < 1e4
	}
	span, err := time.ParseDuration(text)
	return span, err == nil && span > 0
}

// clock finds the last time that a clock showed this.
func clock(text string, now time.Time) (time.Time, error) {
	t, err := time.ParseInLocation("15:04", text, now.Location())
	if err != nil {
		return t, fmt.Errorf(language.Words("%q is not a time; try 14:32"), text)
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
	if errors.Is(err, recorder.ErrRecording) {
		return errors.New(language.Words(err.Error()))
	}
	if err != nil {
		return err
	}
	sample.StayInMemory()
	r, err := sample.Open()
	if err != nil {
		box.Close()
		return err
	}
	defer r.Close()
	complained := false
	complain := func(err error) {
		// A full disk must not end the recording: that is a moment to remember.
		if err != nil && !complained {
			fmt.Fprintln(w, language.Words("This moment could not be recorded. Trying again:"), err)
		}
		complained = err != nil
	}
	writer := box.InBackground(complain)
	defer writer.Close()
	fmt.Fprintln(w, language.Words("Recording. After a slowdown, open another terminal and run: lagbox back 10m"))
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return nil
		case <-tick.C:
			if s, err := r.Read(); err == nil {
				writer.Add(s)
			}
		}
	}
}

// report is what -json prints. Measured are the numbers that the verdicts are about, so that
// somebody else can see what lagbox has seen.
type report struct {
	Version  string             `json:"version"`
	System   string             `json:"system"`
	Verdicts []diagnose.Verdict `json:"verdicts"`
	Measured sample.Snapshot    `json:"measured"`
}

type pastReport struct {
	Version     string             `json:"version"`
	System      string             `json:"system"`
	From        time.Time          `json:"from"`
	To          time.Time          `json:"to"`
	NotRecorded []span             `json:"notRecorded"` // of that nobody knows whether anything was slow
	Episodes    []diagnose.Episode `json:"episodes"`
}

type span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

func past(w io.Writer, folder string, from, to time.Time, asJSON bool) error {
	now := time.Now()
	if to.After(now) {
		to = now
	}
	// A slowdown may have begun earlier and gone on after that time, so look at all of it.
	all, err := recorder.Between(folder, now.Add(-2*view.Kept), now)
	if err != nil {
		return err
	}
	seen := slices.DeleteFunc(slices.Clone(all), func(s sample.Snapshot) bool { return s.Time.Before(from) || s.Time.After(to) })
	found := []diagnose.Episode{}
	for _, e := range diagnose.Episodes(all, sample.System) {
		if e.From.After(to) || !e.To.After(from) {
			continue
		}
		if e.Ongoing = e.Ongoing && now.Sub(e.To) < 3*every; e.Ongoing {
			e.Verdict = e.Present()
		}
		found = append(found, e)
	}
	missing := notRecorded(seen, from, to)
	if asJSON {
		return encode(w, pastReport{version, sample.System, from, to, missing, found})
	}
	if len(seen) == 0 && len(found) == 0 {
		fmt.Fprint(w, language.Words("\n  There is no record of that time.\n\n  Keep `lagbox record` running to capture the next slowdown.\n\n"))
		return nil
	}
	const little = 10 * time.Second
	switch {
	case len(found) > 0:
		events(w, found)
	case seen[len(seen)-1].Time.Sub(seen[0].Time) < little: // too short for an episode
		print(w, diagnose.Explain(seen, sample.System))
	default:
		from, to := hour(seen[0].Time), hour(seen[len(seen)-1].Time)
		if from == to {
			from, to = seen[0].Time.Local().Format("15:04:05"), seen[len(seen)-1].Time.Local().Format("15:04:05")
		}
		fmt.Fprintf(w, language.Words("\n  Nothing was overloaded for 20 seconds or longer between %s and %s.\n\n"), from, to)
		hidden := "If something felt slow, the cause may have been the network, the graphics card or the program itself. These cannot be checked here."
		if seen[len(seen)-1].GPU > 0 {
			hidden = "If something felt slow, the cause may have been the network or the program itself. These cannot be checked here."
		}
		paragraph(w, language.Words(hidden))
	}
	if n := len(seen); n > 0 {
		lasting := diagnose.Explain(seen[max(n-4, 0):], sample.System)
		for _, v := range lasting { // nobody feels these, so they are no event, but they are worse than most
			if v.Cause == diagnose.Failing || v.Cause == diagnose.NoRoom && v.Mild {
				paragraph(w, language.Sentence(v.Headline)+" "+language.Sentence(v.Advice))
			}
		}
	}
	if len(missing) > 0 {
		paragraph(w, faint(holes(missing)))
	}
	return nil
}

// events prints the most important one in full, and the others in the order of time.
func events(w io.Writer, found []diagnose.Episode) {
	worst := found[0]
	head := "\n  %s, for %s\n"
	if worst.Ongoing {
		head = "\n  Since %s, for %s so far\n"
	}
	if worst.Verdict.Cause == diagnose.Killed { // that takes no time
		fmt.Fprintf(w, "\n  %s\n", hour(worst.To))
	} else {
		fmt.Fprintf(w, language.Words(head), hour(worst.From), lasting(worst.To.Sub(worst.From)))
	}
	print(w, []diagnose.Verdict{worst.Verdict})
	const most = 10
	others := slices.Clone(found[1:min(len(found), 1+most)])
	if len(others) == 0 {
		return
	}
	slices.SortFunc(others, func(a, b diagnose.Episode) int { return a.From.Compare(b.From) })
	when, wide := hour, 0
	for _, e := range others {
		if !today(e.From) {
			when = day // all of them, so that they stand in columns
		}
		wide = max(wide, term.Width(lasting(e.To.Sub(e.From))))
	}
	for _, e := range others {
		fmt.Fprintf(w, "  %s   %s   %s\n", when(e.From), term.PadLeft(lasting(e.To.Sub(e.From)), wide), language.Sentence(e.Verdict.Headline))
	}
	if more := len(found) - 1 - most; more > 0 {
		fmt.Fprintf(w, "  "+language.Words("and %d more; lagbox live shows all of them")+"\n", more)
	}
	fmt.Fprintln(w)
}

func paragraph(w io.Writer, text string) {
	for _, line := range term.Wrap(text, wide()) {
		fmt.Fprintf(w, "  %s\n", line)
	}
	fmt.Fprintln(w)
}

// notRecorded returns the times of which nobody knows anything, because lagbox was not running
// or the computer slept. Without them, "nothing was overloaded" would promise too much.
func notRecorded(seen []sample.Snapshot, from, to time.Time) []span {
	const short = 2 * time.Minute // a restart is not worth a line
	missing := []span{}
	last := from
	for _, s := range append(slices.Clone(seen), sample.Snapshot{Time: to}) {
		if s.Time.Sub(last) > short {
			missing = append(missing, span{last, s.Time})
		}
		last = s.Time
	}
	return missing
}

func holes(missing []span) string {
	const most = 5
	var texts []string
	for _, h := range missing[max(len(missing)-most, 0):] {
		end := hour(h.To)
		if h.From.Local().Format(time.DateOnly) == h.To.Local().Format(time.DateOnly) {
			end = h.To.Local().Format("15:04")
		}
		texts = append(texts, hour(h.From)+"–"+end)
	}
	if len(missing) > most {
		texts = append([]string{"…"}, texts...)
	}
	return fmt.Sprintf(language.Words("Not recorded: %s"), strings.Join(texts, ", "))
}

func today(t time.Time) bool {
	return t.Local().Format(time.DateOnly) == time.Now().Format(time.DateOnly)
}

func day(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

// hour leaves out the day only when it is this one.
func hour(t time.Time) string {
	if today(t) {
		return t.Local().Format("15:04")
	}
	return day(t)
}

// wide is how long a line may be: easy to read, and not longer than the terminal.
func wide() int {
	const good, margin = 68, 4
	if columns := term.Columns(); columns > 0 {
		return max(min(good, columns-margin), 20)
	}
	return good
}

func lasting(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	case d < 90*time.Second:
		return fmt.Sprintf(language.Words("%.0f seconds"), d.Round(5*time.Second).Seconds())
	case d < 90*time.Minute:
		return fmt.Sprintf(language.Words("%.0f minutes"), d.Minutes())
	default:
		return language.Numbers(strings.Replace(fmt.Sprintf(language.Words("%.1f hours"), d.Hours()), ".0", "", 1))
	}
}

func encode(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

const month = 30 * 24 * time.Hour

// logged tells what Windows wrote down about the health of this computer.
func logged(w io.Writer, asJSON bool) error {
	found, err := notes.Since(time.Now().Add(-3 * month))
	if err != nil && len(found) == 0 {
		return err
	}
	if err != nil && !asJSON {
		defer paragraph(w, faint(language.Words(view.NoNotes(true, true))))
	}
	if asJSON {
		if found == nil {
			found = []notes.Note{}
		}
		return errors.Join(encode(w, found), err)
	}
	if len(found) == 0 {
		fmt.Fprint(w, language.Words("\n  Windows has recorded no overheating, crashes or disk errors in the last three months.\n\n"))
		return nil
	}
	fmt.Fprintf(w, "\n  %s\n\n", bold(language.Words("Recorded by Windows in the last three months")))
	for _, n := range found {
		lines := term.Wrap(language.Sentence(n.Text), 54)
		if n.Count > 1 && n.Kind != notes.Crash && n.Kind != notes.Hang {
			lines = append(lines, faint(fmt.Sprintf(language.Words("%d times since %s"), n.Count, n.First.Local().Format("2006-01-02"))))
		}
		for i, line := range lines {
			when := strings.Repeat(" ", 16)
			if i == 0 {
				when = n.Time.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintf(w, "  %s   %s\n", when, line)
		}
	}
	if slices.ContainsFunc(found, func(n notes.Note) bool { return n.Serious }) {
		fmt.Fprintf(w, "\n  %s\n", language.Words("Some of these events can lead to data loss. Back up important files."))
	}
	fmt.Fprintln(w)
	return nil
}

// lately returns what Windows wrote down in the last week and somebody should know.
func lately() (notes.Note, bool) {
	found, _ := notes.Since(time.Now().Add(-7 * 24 * time.Hour))
	i := slices.IndexFunc(found, func(n notes.Note) bool { return n.Serious || n.Kind == notes.Firmware })
	if i < 0 {
		return notes.Note{}, false
	}
	return found[i], true
}

func now(w io.Writer, folder string, seconds int, asJSON bool) error {
	type warning struct {
		notes.Note
		ok bool
	}
	noted := make(chan warning, 1)
	go func() {
		n, ok := lately()
		noted <- warning{n, ok}
	}()
	seconds = max(seconds, 1)
	if styled && !asJSON {
		fmt.Fprint(w, faint(fmt.Sprintf(language.Words("\n  Checking this computer for %d seconds"), seconds)))
	}
	verdicts, seen, err := look.Now(folder, seconds)
	if err != nil {
		return err
	}
	if styled && !asJSON {
		fmt.Fprint(w, "\r\x1b[2K\x1b[1A") // the answer takes the place of that line
	}
	if asJSON {
		return encode(w, report{version, sample.System, verdicts, diagnose.Mean(seen)})
	}
	print(w, verdicts)
	select {
	case n := <-noted:
		if n.ok {
			text := fmt.Sprintf(language.Words("%s, recorded by Windows: %s"), n.Time.Local().Format("2006-01-02 15:04"), language.Sentence(n.Text))
			for _, line := range term.Wrap(text, wide()) {
				fmt.Fprintf(w, "  %s\n", line)
			}
			fmt.Fprintf(w, "  %s\n\n", faint(language.Words("See also: lagbox events")))
		}
	default: // a log that takes this long is not worth waiting for
	}
	return nil
}

func print(w io.Writer, verdicts []diagnose.Verdict) {
	v := verdicts[0]
	fmt.Fprintln(w)
	for _, line := range term.Wrap(language.Sentence(v.Headline), wide()) {
		fmt.Fprintf(w, "  %s\n", bold(line))
	}
	fmt.Fprintln(w)
	for _, text := range []string{v.Because, v.Advice} {
		for _, line := range term.Wrap(language.Sentence(text), wide()) {
			fmt.Fprintf(w, "  %s\n", line)
		}
		fmt.Fprintln(w)
	}
	name, value, widest := 0, 0, 0
	var facts []diagnose.Fact
	var lines [][3]string
	for _, f := range v.Facts {
		f = language.Fact(f)
		facts = append(facts, f)
		name, value = max(name, term.Width(f.Name)), max(value, term.Width(f.Value))
	}
	for _, f := range facts {
		normal := ""
		if f.Normal != "" {
			normal = language.Words("normal: ") + f.Normal
			widest = max(widest, name+3+value+3+term.Width(normal))
		}
		lines = append(lines, [3]string{f.Name, f.Value, normal})
	}
	for _, l := range lines {
		switch columns := term.Columns(); {
		case columns > 0 && widest+2 >= columns: // one below the other
			fmt.Fprintf(w, "  %s\n    %s\n", l[0], strings.TrimRight(l[1]+"   "+faint(l[2]), " "))
		case l[2] == "":
			fmt.Fprintf(w, "  %s   %s\n", term.Pad(l[0], name), l[1])
		default:
			fmt.Fprintf(w, "  %s   %s   %s\n", term.Pad(l[0], name), term.Pad(l[1], value), faint(l[2]))
		}
	}
	for _, other := range verdicts[1:] {
		fmt.Fprintf(w, language.Words("\n  Also: %s\n"), language.Sentence(other.Headline))
	}
	fmt.Fprintln(w)
}
