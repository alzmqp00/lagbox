// Command lagbox says in one sentence why the computer is slow.
package main

import (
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

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/look"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/window"
)

const usage = `lagbox explains why a computer is slow.

  lagbox              check the computer now (takes four seconds)
  lagbox record       record until Ctrl+C is pressed; the last 24 hours are kept
  lagbox back 10m     show what happened in the last ten minutes
  lagbox at 14:32     show what happened around that time
  lagbox events       overheating, crashes and disk errors recorded by Windows
  lagbox forget       delete the record
  lagbox window       open the window (Windows; the same as a double click)
  lagbox language en  answer in English from now on; or zh-TW, or system
  lagbox startup      show how to start recording at login

  -json               machine-readable output, always in English
  -lang zh-TW         answer in Traditional Chinese this time; en for English
  -version            print the version

The record contains only program names and numbers. It stays on this computer, takes
at most 20 MB, and is stored in:
  %s
`

const usageChinese = `lagbox 說明電腦變慢的原因。

  lagbox              立即檢查（約四秒）
  lagbox record       持續記錄，按 Ctrl+C 停止；保留最近 24 小時
  lagbox back 10m     顯示最近十分鐘發生的狀況
  lagbox at 14:32     顯示該時間前後發生的狀況
  lagbox events       Windows 記錄的過熱、當機與磁碟錯誤
  lagbox forget       刪除紀錄
  lagbox window       開啟視窗（Windows，與雙擊程式相同）
  lagbox language en  之後都使用英文；也可以是 zh-TW 或 system
  lagbox startup      說明如何在登入時自動開始記錄

  -json               供程式讀取的格式，一律使用英文
  -lang en            這次使用英文；zh-TW 為繁體中文
  -version            顯示版本

紀錄只包含程式名稱與數值，只保存在這台電腦，最多 20 MB，位於：
  %s
`

// language is what the answers are given in.
var language speak.Language

// usualLanguage is what is used when nobody asks for one: the language of the system.
var usualLanguage = ""

// version is set when a release is built.
var version = "development"

func main() {
	restore := openScreen()
	if len(os.Args) == 1 && startedByDoubleClick() {
		os.Args = append(os.Args, "window")
	}
	err := run(os.Args[1:], os.Stdout)
	restore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "lagbox:", err)
		os.Exit(1)
	}
}

func run(args []string, w io.Writer) error {
	folder, noFolder := recorder.Folder() // only some commands need it
	if noFolder != nil {
		folder = noFolder.Error()
	}
	flags := flag.NewFlagSet("lagbox", flag.ContinueOnError)
	flags.SetOutput(w)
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
	for { // flags may come before or after the command
		if err := flags.Parse(args); err != nil {
			if !errors.Is(err, flag.ErrHelp) {
				return err
			}
			words = []string{"help"}
			break
		}
		if flags.NArg() == 0 {
			break
		}
		words, args = append(words, flags.Arg(0)), flags.Args()[1:]
	}
	var err error
	if language, err = speak.Choose(*lang); err != nil {
		return err
	}
	if help || len(words) > 0 && words[0] == "help" {
		text := usage
		if language.Is("zh-TW") {
			text = usageChinese
		}
		fmt.Fprintf(w, text, folder)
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
	switch command {
	case "":
		return now(w, folder, *seconds, *asJSON)
	case "events":
		return events(w, *asJSON)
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
			return errors.New("the recorder is running; stop it with Ctrl+C or close its window, then try again")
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
	case "language":
		if noFolder != nil {
			return noFolder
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
		text, err := startup(sample.System, path)
		fmt.Fprint(w, text)
		return err
	}
	return fmt.Errorf("unknown command %q; see lagbox help", command)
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

func past(w io.Writer, folder string, from, to time.Time, asJSON bool) error {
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
		fmt.Fprint(w, language.Words("\n  There is no record of that time.\n\n  Keep `lagbox record` running to capture the next slowdown.\n\n"))
		return nil
	}
	if len(found) == 0 {
		hidden := language.Words("If something felt slow, the cause may have been the network, the graphics card or the program itself. These cannot be checked here.")
		if seen[len(seen)-1].GPU > 0 {
			hidden = language.Words("If something felt slow, the cause may have been the network or the program itself. These cannot be checked here.")
		}
		fmt.Fprintf(w, language.Words("\n  Nothing was overloaded between %s and %s.\n\n"), hour(seen[0].Time), hour(seen[len(seen)-1].Time))
		for _, line := range wrap(hidden, 68) {
			fmt.Fprintf(w, "  %s\n", line)
		}
		fmt.Fprintln(w)
		return nil
	}
	worst := found[0]
	fmt.Fprintf(w, language.Words("\n  %s, for %s\n"), hour(worst.From), lasting(worst.To.Sub(worst.From)))
	print(w, []diagnose.Verdict{worst.Verdict})
	for _, e := range found[1:min(len(found), 5)] {
		fmt.Fprintf(w, "  %s   %s\n", hour(e.From), language.Sentence(e.Verdict.Headline))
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
		return fmt.Sprintf(language.Words("%.0f seconds"), d.Round(5*time.Second).Seconds())
	case d < 90*time.Minute:
		return fmt.Sprintf(language.Words("%.0f minutes"), d.Minutes())
	default:
		return fmt.Sprintf(language.Words("%.0f hours"), d.Hours())
	}
}

func encode(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

const month = 30 * 24 * time.Hour

// events tells what Windows wrote down about the health of this computer.
func events(w io.Writer, asJSON bool) error {
	found, err := notes.Since(time.Now().Add(-3 * month))
	if err != nil {
		return err
	}
	if asJSON {
		if found == nil {
			found = []notes.Note{}
		}
		return encode(w, found)
	}
	if len(found) == 0 {
		fmt.Fprint(w, language.Words("\n  Windows has recorded no overheating, crashes or disk errors in the last three months.\n\n"))
		return nil
	}
	fmt.Fprintf(w, "\n  %s\n\n", bold(language.Words("Recorded by Windows in the last three months")))
	for _, n := range found {
		lines := wrap(language.Sentence(n.Text), 54)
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
	verdicts, _, err := look.Now(folder, seconds)
	if err != nil {
		return err
	}
	if styled && !asJSON {
		fmt.Fprint(w, "\r\x1b[2K\x1b[1A") // the answer takes the place of that line
	}
	if asJSON {
		return encode(w, verdicts)
	}
	print(w, verdicts)
	select {
	case n := <-noted:
		if n.ok {
			text := fmt.Sprintf(language.Words("%s, recorded by Windows: %s"), n.Time.Local().Format("2006-01-02 15:04"), language.Sentence(n.Text))
			for _, line := range wrap(text, 68) {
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
	fmt.Fprintf(w, "\n  %s\n\n", bold(language.Sentence(v.Headline)))
	for _, text := range []string{v.Because, v.Advice} {
		for _, line := range wrap(language.Sentence(text), 68) {
			fmt.Fprintf(w, "  %s\n", line)
		}
		fmt.Fprintln(w)
	}
	name, value := 0, 0
	var facts []diagnose.Fact
	for _, f := range v.Facts {
		f = language.Fact(f)
		facts = append(facts, f)
		name, value = max(name, width(f.Name)), max(value, width(f.Value))
	}
	pad := func(text string, to int) string { return text + strings.Repeat(" ", max(to-width(text), 0)) }
	for _, f := range facts {
		line := pad(f.Name, name) + "   " + f.Value
		if f.Normal != "" {
			line = pad(f.Name, name) + "   " + pad(f.Value, value) + "   " + faint(language.Words("normal: ")+f.Normal)
		}
		fmt.Fprintf(w, "  %s\n", line)
	}
	for _, other := range verdicts[1:] {
		fmt.Fprintf(w, language.Words("\n  Also: %s\n"), language.Sentence(other.Headline))
	}
	fmt.Fprintln(w)
}

// width is the space that a text takes on a screen. Chinese characters take two places.
func width(text string) int {
	n := 0
	for _, r := range text {
		n++
		if wide(r) {
			n++
		}
	}
	return n
}

func wide(r rune) bool { return r >= 0x2e80 && r <= 0xffef || r >= 0x20000 }

// wrap breaks a text into lines, between words or between Chinese characters.
func wrap(text string, limit int) []string {
	var lines []string
	line, used := "", 0
	add := func(word string, space bool) {
		if space && line != "" {
			word = " " + word
		}
		if line != "" && used+width(word) > limit {
			lines = append(lines, line)
			line, used, word = "", 0, strings.TrimLeft(word, " ")
		}
		line, used = line+word, used+width(word)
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
