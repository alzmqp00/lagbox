package speak

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/sample"
)

const gb = 1 << 30

// everything returns all kinds of answers, for now and for the past.
func everything() []diagnose.Verdict {
	calm := func() sample.Snapshot {
		return sample.Snapshot{
			Cores: 8, CPU: 0.12, Speed: 1.1, MemTotal: 16 * gb, MemFree: 7 * gb, Commit: 0.5, PageIns: 3, DiskBusy: 0.04, DiskDelay: 300 * time.Microsecond, DiskWrite: 3e5, GPU: 0.1,
			Programs: []sample.Program{{Name: "Chrome", CPU: 0.3, Memory: 4 * gb, Write: 2e5}, {Name: "Windows antivirus", CPU: 0.2, Memory: gb, Write: 1e5}, {Name: "Code", Memory: gb}},
		}
	}
	type s = *sample.Snapshot
	ms := time.Millisecond
	changes := []func(s){
		func(x s) {},
		func(x s) { x.GPU = -1 },
		func(x s) { x.CPU, x.DiskBusy, x.GPU = -1, -1, -1; x.Programs = nil },
		func(x s) { x.CPU, x.GPU, x.MemTotal = -1, -1, 0 },
		func(x s) { x.DiskBusy, x.GPU = -1, -1 },
		func(x s) { x.MemFree = 2 * gb },
		func(x s) { x.Alarm, x.Programs[0].Memory = 4, 20*gb },
		func(x s) { x.MemFree, x.PageIns, x.DiskDelay = gb/4, 2500, ms },
		func(x s) { x.MemFree, x.PageIns, x.DiskDelay, x.Commit, x.Zram = gb/4, 2500, ms, 0.99, true },
		func(x s) { x.MemFree, x.PageIns, x.Commit = gb/4, 0, 0.99 },
		func(x s) { x.MemFree, x.PageIns, x.DiskDelay, x.Programs = gb/4, 2500, ms, nil },
		func(x s) { x.MemFree, x.PageIns, x.DiskDelay, x.Programs[0].Memory = gb/4, 2500, ms, 2*gb },
		func(x s) { x.MemFree, x.PageIns, x.DiskDelay, x.Programs[0].Name = gb/4, 2500, ms, "Windows services" },
		func(x s) { x.DiskBusy, x.DiskDelay, x.Programs[1].Write, x.DiskWrite = 1, 60*ms, 2e8, 2.1e8 },
		func(x s) { x.DiskBusy, x.DiskDelay, x.Programs[2].Write, x.DiskWrite = 1, 60*ms, 2e8, 2.1e8 },
		func(x s) { x.DiskBusy, x.DiskDelay, x.DiskWrite = 1, 60*ms, 9e8 },
		func(x s) { x.DiskBusy, x.DiskDelay, x.Programs[2].Write, x.DiskWrite = 1, 5*ms, 2e8, 2.1e8 },
		func(x s) { x.DiskBusy, x.DiskDelay, x.DiskWrite = 1, 5*ms, 9e8 },
		func(x s) { x.CPU, x.Speed = 0.7, 0.35 },
		func(x s) { x.CPU, x.Programs[0].CPU = 0.97, 7 },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Slower = 0.97, 7, 2.1 },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Slower = 0.91, 4, 6 },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Slower = 0.97, 7, 1.2 },
		func(x s) { x.CPU, x.Programs[0].CPU = -1, 7.8 },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Programs[1].CPU, x.Programs[2].CPU, x.Slower = 0.97, 3, 2, 1, 3 },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Programs[1].CPU, x.Slower = 0.97, 3, 0, 1.2 },
		func(x s) { x.CPU, x.Programs = 0.97, nil },
		func(x s) { x.GPU, x.Programs[0].GPU = 0.98, 0.9 },
		func(x s) { x.GPU = 0.98 },
		func(x s) { x.Programs[0].Peak, x.Programs[0].CPU = 0.99, 1.05 },
		func(x s) { x.Programs[0].Peak, x.Programs[0].CPU, x.Cores, x.CPU = 0.99, 1.05, 2, 0.6 },
		func(x s) { x.Programs[0].Peak, x.Programs[0].CPU, x.CPU = 0.99, 1.05, -1 },
		func(x s) { x.Hung = []string{"Code"} },
		func(x s) { x.Hung, x.CPU, x.Programs[0].CPU = []string{"Code"}, 0.97, 7 },
		func(x s) { x.Worst = 300 * ms },
		func(x s) { x.Late = 20 * ms },
		func(x s) {
			x.MemFree, x.PageIns, x.PageOuts, x.DiskDelay, x.Programs[2].Reserved = 2*gb, 25000, 25000, ms, 9*gb
		},
		func(x s) {
			x.MemFree, x.PageIns, x.PageOuts, x.DiskDelay, x.Programs[2].Reserved = 2*gb, 25000, 25000, ms, 20*gb
		},
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Draining: true} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Starved: true} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Hot: 0.4} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Heat: 97, Watts: 31} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Saving: "battery saver"} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Saving: "efficiency mode"} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Saving: "power plan"} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Battery: true} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, 0.5, &sample.Power{Watts: 15, MaxWatts: 15} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.95, 1.1, &sample.Power{Best: 1.7, Watts: 45} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.6, 0.8, &sample.Power{Limit: 0.7} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.6, 1.2, &sample.Power{Hot: 0.3} },
		func(x s) { x.Commit, x.CommitLimit, x.Programs[0].Reserved = 0.96, 20*gb, 9*gb },
		func(x s) { x.Commit, x.CommitLimit, x.Programs[2].Reserved = 0.995, 20*gb, 9*gb },
		func(x s) { x.Commit, x.CommitLimit = 0.995, 20*gb },
		func(x s) { x.CPU, x.Fetch, x.Programs[2].CPU = 0.6, 420, 4.5 },
		func(x s) { x.CPU, x.Fetch, x.UsualFetch = 0.6, 170, 70 },
		func(x s) { x.Drivers = 0.8 },
		func(x s) { x.Stolen = 0.4 },
		func(x s) { x.SystemFree, x.SystemSize = gb/10, 400*gb },
		func(x s) { x.SystemFree, x.SystemSize = 5*gb, 400*gb },
		func(x s) { x.Card = &sample.Card{Memory: 8 * gb, Used: 8 * gb, Spilled: 2 * gb} },
		func(x s) { x.GPU, x.Programs[2].GPU, x.Card = 0.98, 0.9, &sample.Card{Memory: 8 * gb, Resting: true} },
		func(x s) { x.GPU, x.Card = 0.98, &sample.Card{Memory: 8 * gb, Heat: 91, TooHot: 90} },
		func(x s) { x.Sent, x.Resent = 300, 0.12 },
		func(x s) { x.Blocked = []string{"Code"} },
		func(x s) { x.CPU, x.Speed, x.Power = 0.7, -1, &sample.Power{Hot: 1} },
		func(x s) { x.CPU, x.Programs[0].CPU, x.Programs[0].Name = 0.97, 7, sample.MacOwn },
		func(x s) { x.CPU, x.Programs[1].CPU, x.Programs[2].Requests = 0.7, 4.5, 30000 },
		func(x s) { x.CPU, x.Programs[1].CPU = 0.4, 1.5 },
		func(x s) { x.CPU, x.Programs[1].CPU, x.Programs[2].Requests = 0.97, 7, 30000 },
		func(x s) { x.CPU, x.Programs[1].CPU = 0.97, 7 },
		func(x s) { x.Programs[1].Peak, x.Programs[1].CPU = 0.88, 0.89 },
		func(x s) { x.CPU, x.Programs[2].CPU, x.Programs[2].By = 0.97, 7, "Chrome" },
		func(x s) { x.CPU, x.Programs[0].CPU = 0.97, 7 }, // a browser with a page that never stops
		func(x s) { x.Programs[0].Peak, x.Programs[0].CPU = 0.99, 1.05 },
		func(x s) { x.Ports, x.Programs[2].Ports = 0.97, 15800 },
		func(x s) { x.Ports, x.Programs[2].Ports = 0.97, 80 },
		func(x s) { x.Killed = 1 },
		func(x s) { // Linux inside Windows, which keeps what it once had
			x.MemFree, x.PageIns, x.PageOuts, x.Programs[0] = gb/4, 2500, 2500, sample.Program{Name: "WSL", Memory: 9 * gb}
		},
		func(x s) { x.Programs[2].Peak, x.Programs[2].CPU, x.Programs[2].By = 0.99, 1.05, "Chrome" },
		func(x s) { x.Drive = &sample.Drive{Failing: "failing"} },
		func(x s) { x.Drive = &sample.Drive{Failing: "read-only"} },
		func(x s) { x.Drive = &sample.Drive{Failing: "worn out"} },
		func(x s) { x.MemFree, x.PageIns, x.Kernel, x.Programs = gb/4, 2500, 6*gb, nil },
		func(x s) {
			x.MemFree, x.PageIns, x.DiskDelay, x.Thrash, x.Hidden, x.Programs[0].Faults = gb/4, 2500, ms, 2100, 2*gb, 2300
		},
		func(x s) {
			x.DiskBusy, x.DiskDelay, x.DiskWrite, x.BestWrite, x.WriteSize, x.Unwritten = 1, 60*ms, 9e7, 2e9, 1<<19, 3*gb
			x.Drive = &sample.Drive{Spins: true, Heat: 90, TooHot: 86}
		},
	}
	out := diagnose.Explain(nil, "Windows")
	for _, change := range changes {
		var record []sample.Snapshot
		for i := range 6 {
			x := calm()
			x.Time = time.Date(2026, 12, 22, 12, 0, 5*i, 0, time.UTC)
			change(&x)
			record = append(record, x)
		}
		for _, name := range []string{"Windows", "Linux"} {
			out = append(out, diagnose.Explain(record, name)...)
			for _, e := range diagnose.Episodes(record, name) {
				out = append(out, e.Verdict)
			}
		}
	}
	return out
}

// left finds English that a translation has forgotten. Where the letters are others, any
// word gives it away; in the others the small words do, which only English has.
func left(l *Language, text string) string {
	text = regexp.MustCompile(`Chrome|Code|Windows|Linux|macOS|lagbox|record|chrome|[KMG]B(/s)?|\b[mn]s\b|SSD|USB|WLAN|Wi-Fi|Disk \d|\(?0x[0-9A-F]+\)?|PowerShell|Ctrl\+C|Ctrl\+Shift\+Esc|Shift\+Esc|journalctl -k|WSL|wsl --shutdown|Docker|Dev Drive|Web`).ReplaceAllString(text, "")
	foreign := regexp.MustCompile(`[A-Za-z]{2,}|[$@]\d`)
	if l.latin {
		foreign = regexp.MustCompile(`(?i)\b(the|your|you|were|had|is|are|of|and|that|with|this|which|from|it|to)\b|[$@]\d`)
	}
	return foreign.FindString(text)
}

func TestEverythingCanBeSaidInEveryLanguage(t *testing.T) {
	all := everything()
	if len(all) < 80 {
		t.Fatalf("only %d answers were tried", len(all))
	}
	for tag, l := range languages {
		seen := map[string]bool{}
		check := func(english, other string) {
			if seen[english] || english == "" {
				return
			}
			seen[english] = true
			if word := left(l, other); word != "" || regexp.MustCompile(`[A-Za-z]{3}`).MatchString(english) && other == english {
				t.Errorf("%s: %q is left of %q\n\t%s", tag, word, english, other)
			}
		}
		for _, v := range all {
			for _, f := range v.Facts {
				o := l.Fact(f)
				if _, known := l.names[f.Name]; known || strings.Contains(f.Name, " ") {
					check(f.Name, o.Name)
				}
				if word := left(l, o.Value+"|"+o.Normal); word != "" {
					t.Errorf("%s: %q is left in the fact %+v", tag, word, o)
				}
			}
			for _, text := range []string{v.Headline, v.Because, v.Advice} {
				check(text, l.Sentence(text))
			}
		}
		// Windows can write down many things, and each of them needs a sentence.
		for _, n := range notes.Examples() {
			check(n, l.Sentence(n))
		}
	}
}

func TestEveryLanguageIsComplete(t *testing.T) {
	verbs := regexp.MustCompile(`%(?:\[\d\])?[.\d]*[a-z]`)
	for tag, l := range languages {
		if l.name != tag || l.own == "" || l.again == "" || !strings.Contains(l.usage, "%s") || !slices.Contains(order, tag) {
			t.Errorf("%s: something is missing", tag)
		}
		for english, other := range l.words {
			if a, b := len(verbs.FindAllString(english, -1)), len(verbs.FindAllString(other, -1)); a != b {
				t.Errorf("%s: %q has %d places to fill in, and %q has %d", tag, english, a, other, b)
			}
			if strings.Count(english, "\n") != strings.Count(other, "\n") {
				t.Errorf("%s: %q has other lines than %q", tag, other, english)
			}
		}
		for english := range chinese.words {
			if _, ok := l.words[english]; !ok {
				t.Errorf("%s: no translation for %q", tag, english)
			}
		}
		for english := range chinese.names {
			if _, ok := l.names[english]; !ok {
				t.Errorf("%s: no name for %q", tag, english)
			}
		}
		for _, command := range []string{"record", "back 10m", "at 14:32", "events", "live", "forget", "window", "language", "startup", "-json", "-lang", "-version"} {
			if !strings.Contains(l.usage, command) {
				t.Errorf("%s: the help does not explain %q", tag, command)
			}
		}
	}
}

func TestExamplesInChinese(t *testing.T) {
	for english, want := range map[string]string{
		"Node.js holds 844 MB of 968 MB. Linux has to use the disk as extra memory, which is many times slower.":                                  "Node.js 使用了 844 MB（共 968 MB）。Linux 必須改用磁碟存放記憶體的內容，速度會慢許多倍。",
		"If it happens again, close Node.js. That gives back up to 844 MB.":                                                                       "若再次發生，關閉 Node.js 最多可釋放 844 MB。",
		"It kept 11 of 16 cores busy, and everything else took about 6 times as long.":                                                            "它占用了 16 個核心中的 11 個，其他工作所需時間約為平常的 6 倍。",
		"No single program is the cause. The largest users are Chrome, Node.js and Windows antivirus. Everything else takes about twice as long.": "沒有單一程式是主要原因。使用最多的是 Chrome、Node.js 和 Windows 防毒。其他工作所需時間約為平常的 2 倍。",
	} {
		if got := chinese.Sentence(english); got != want {
			t.Errorf("%s\n got %s\nwant %s", english, got, want)
		}
	}
	if got := (Language{}).Sentence("Your computer is out of memory."); got != "Your computer is out of memory." {
		t.Error(got)
	}
}

func TestChoosingALanguage(t *testing.T) {
	for asked, want := range map[string]string{"en": "", "en-GB": "", "zh-TW": "zh-TW", "zh_tw": "zh-TW", "ZH": "zh-TW", "zh_HK.UTF-8": "zh-TW", "zh-Hant-MO": "zh-TW"} {
		if l, err := Choose(asked); err != nil || l.name != want {
			t.Errorf("%s: %q %v", asked, l.name, err)
		}
	}
	if _, err := Choose("tlh"); err == nil {
		t.Error("speaks Klingon")
	}
	if got := Languages(); got[0] != (Name{"en", "English"}) || got[1] != (Name{"zh-TW", "繁體中文"}) || len(got) != len(languages)+1 {
		t.Errorf("%v", got)
	}
}

// Every text of the program that goes through Words must be in the list.
func TestTheProgramItselfIsTranslated(t *testing.T) {
	var code []byte
	for _, name := range []string{"main.go", "startup.go"} {
		b, err := os.ReadFile("../../cmd/lagbox/" + name)
		if err != nil {
			t.Fatal(err)
		}
		code = append(code, b...)
	}
	texts := regexp.MustCompile("language\\.Words\\((\"(?:[^\"\\\\]|\\\\.)*\")\\)").FindAllStringSubmatch(string(code), -1)
	if len(texts) < 12 {
		t.Fatalf("found only %d texts", len(texts))
	}
	for _, m := range texts {
		text := strings.NewReplacer(`\n`, "\n", `\"`, `"`).Replace(strings.Trim(m[1], `"`))
		if _, ok := chinese.words[text]; !ok {
			t.Errorf("no translation for %q", text)
		}
	}
}

func TestNumbersOfEveryLanguage(t *testing.T) {
	const text = "7.0 GB of 16 GB, 12.5 ms, 97%, version 1.27.5, python3.11 and Node.js 2.4 KB/s"
	for tag, want := range map[string]string{
		"en": text, "ja": text,
		"de":    "7,0 GB of 16 GB, 12,5 ms, 97\u00a0%, version 1.27.5, python3.11 and Node.js 2,4 KB/s",
		"fr":    "7,0 Go of 16 Go, 12,5 ms, 97\u00a0%, version 1.27.5, python3.11 and Node.js 2,4 Ko/s",
		"pt-BR": "7,0 GB of 16 GB, 12,5 ms, 97%, version 1.27.5, python3.11 and Node.js 2,4 KB/s",
	} {
		l, err := Choose(tag)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Numbers(text); got != want || l.Numbers(got) != want {
			t.Errorf("%s: %q", tag, got)
		}
	}
}

func TestNamesWithAnArticle(t *testing.T) {
	const reason = "Windows antivirus is reading and writing 191 MB per second, and other programs have to wait."
	for tag, want := range map[string]string{
		"de": "Der Windows-Virenschutz liest", "fr": "L'antivirus Windows lit", "es": "El antivirus de Windows está", "pt-BR": "O antivírus do Windows está",
	} {
		l, _ := Choose(tag)
		if got := l.Sentence(reason); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %s", tag, got)
		}
		if got := l.Sentence(strings.Replace(reason, "Windows antivirus", "ffmpeg", 1)); !strings.HasPrefix(got, "ffmpeg ") && !strings.HasPrefix(got, "O ffmpeg ") {
			t.Errorf("%s: %s", tag, got)
		}
		if got := l.Sentence("Your computer is working normally, but Windows antivirus is using a full processor core."); strings.Contains(got, want[:5]) {
			t.Errorf("%s: a capital letter in the middle of a sentence: %s", tag, got)
		}
	}
}

// Names that look like a part of a sentence. All of these came out wrong once.
func TestStrangeNames(t *testing.T) {
	german, _ := Choose("de")
	for english, want := range map[string]string{
		"It keeps 1.9 of 2 cores busy, and other programs get only the remaining time.":                                           "1,9 von 2",
		"Only 1.0 GB of 16 GB is free. The largest share, 4.0 GB, is used by Windows services. The program was started by Teams.": "belegt der Windows-Dienstprozess. Gestartet",
		"The largest share, 4.0 GB, is used by Node.js.":                                                                          "belegt Node.js.",
		"a$1 is using a full processor core.":                                                                                     "a$1 lastet einen Prozessorkern vollständig aus.",
		"b*1@1 is using a full processor core.":                                                                                   "b*1@1 lastet einen Prozessorkern vollständig aus.",
		"No single program is the cause. The largest user is Bang & Olufsen.":                                                     "Bang & Olufsen",
	} {
		if got := german.Sentence(english); !strings.Contains(got, want) {
			t.Errorf("%q: %q", english, got)
		}
	}
}

// Two rules knew only whole numbers of cores, and half of the sentence stayed English.
func TestSmallNumbersOfCores(t *testing.T) {
	for tag, l := range languages {
		for _, english := range []string{
			"It keeps 1.9 of 2 cores busy, and other programs get only the remaining time.",
			"It kept 1.9 of 2 cores busy, and everything else took about 3 times as long.",
			"The checks keep 1.3 of 16 cores busy, and a program that opens a file has to wait until its check is complete.",
			"The largest share, 4.0 GB, is used by Windows services. The program was started by Chrome.",
			"The largest share, 4.0 GB, is used by macOS itself. macOS does not let other programs look into its own. Activity Monitor shows which one it is.",
		} {
			if got := l.Sentence(english); left(l, strings.ReplaceAll(got, "Activity Monitor", "")) != "" {
				t.Errorf("%s: %s", tag, got)
			}
		}
	}
}
