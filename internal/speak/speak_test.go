package speak

import (
	"os"
	"regexp"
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

func TestEverythingCanBeSaidInChinese(t *testing.T) {
	allowed := regexp.MustCompile(`Chrome|Code|Windows|Linux|macOS|lagbox|record|[KMG]B(/s)?|\b[mn]s\b|SSD|USB|Disk \d|\(0x[0-9A-F]+\)`)
	english := regexp.MustCompile(`[A-Za-z]{2,}|[.,;] |\.$|[$@]\d`)
	all := everything()
	if len(all) < 80 {
		t.Fatalf("only %d answers were tried", len(all))
	}
	seen := map[string]bool{}
	for _, v := range all {
		texts := []string{v.Headline, v.Because, v.Advice}
		for _, f := range v.Facts {
			o := chinese.Fact(f)
			if left := english.FindString(allowed.ReplaceAllString(o.Name+"|"+o.Value+"|"+o.Normal, "")); left != "" {
				t.Errorf("%q is left in the fact %+v", left, o)
			}
		}
		for _, text := range texts {
			if seen[text] {
				continue
			}
			seen[text] = true
			other := chinese.Sentence(text)
			if left := english.FindString(allowed.ReplaceAllString(other, "")); left != "" {
				t.Errorf("%q is left of %q\n\t%s", left, text, other)
			}
		}
	}
}

// Windows can write down many things, and each of them needs a Chinese sentence.
func TestNotesInChinese(t *testing.T) {
	english := regexp.MustCompile(`[A-Za-z]{2,}|\.$`)
	all := notes.Examples()
	if len(all) < 25 {
		t.Fatalf("only %d", len(all))
	}
	for _, n := range all {
		text := strings.NewReplacer("Windows", "", "chrome", "", "0x9F", "").Replace(chinese.Sentence(n))
		if left := english.FindString(text); left != "" {
			t.Errorf("%q is left of %q: %s", left, n, text)
		}
	}
}

func TestExamplesInChinese(t *testing.T) {
	for english, want := range map[string]string{
		"Node.js holds 844 MB of 968 MB. Linux has to use the disk as extra memory, which is many times slower.":                                  "Node.js 使用了 844 MB（共 968 MB）。Linux 必須改用磁碟存放記憶體的內容，速度會慢許多倍。",
		"If it happens again, close Node.js. That gives back up to 844 MB.":                                                                       "若再次發生，關閉 Node.js 最多可釋放 844 MB。",
		"It kept 11 of 16 cores busy, and everything else took about 6 times as long.":                                                            "它占用了 16 個核心中的 11 個，其他工作所需時間約為平常的 6 倍。",
		"No single program is the cause. The largest users are Chrome, Node.js and Windows antivirus. Everything else takes about twice as long.": "沒有單一程式是主要原因，使用最多的是 Chrome、Node.js、Windows 防毒。其他工作所需時間約為平常的 2 倍。",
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
	for asked, want := range map[string]string{"en": "", "zh-TW": "zh-TW", "zh_tw": "zh-TW", "ZH": "zh-TW"} {
		if l, err := Choose(asked); err != nil || l.name != want {
			t.Errorf("%s: %q %v", asked, l.name, err)
		}
	}
	if _, err := Choose("tlh"); err == nil {
		t.Error("speaks Klingon")
	}
	for tag, want := range map[string]bool{"zh_TW.UTF-8": true, "zh-Hant-HK": true, "zh_CN.UTF-8": false} {
		if traditional(tag) != want {
			t.Errorf("%s", tag)
		}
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
