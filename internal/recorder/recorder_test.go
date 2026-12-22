package recorder

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

var noon = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(i int) sample.Snapshot {
	return sample.Snapshot{Time: noon.Add(time.Duration(i) * 5 * time.Second), Cores: 8, CPU: 0.5, MemTotal: 16 << 30, MemFree: 4 << 30,
		Programs: []sample.Program{{Name: "Chrome", CPU: 2, Memory: 3 << 30}, {Name: "idle thing", CPU: 0.01, Memory: 1 << 20}}}
}

func snapshot(when time.Time) sample.Snapshot {
	s := at(0)
	s.Time = when
	return s
}

func TestReadsBackWhatMatters(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	for i := range 100 {
		if err := b.Add(at(i)); err != nil {
			t.Fatal(err)
		}
	}
	b.Close()
	got, err := Between(dir, noon.Add(50*time.Second), noon.Add(100*time.Second))
	if err != nil || len(got) != 11 {
		t.Fatalf("%d snapshots, %v", len(got), err)
	}
	if p := got[0].Programs; len(p) != 1 || p[0].Name != "Chrome" || got[0].CPU != 0.5 {
		t.Fatalf("%+v", got[0])
	}
}

func TestNeverGrowsPastItsLimit(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	for i := range 80000 { // more than four days
		if err := b.Add(at(i)); err != nil {
			t.Fatal(err)
		}
	}
	b.Close()
	parts, _ := list(dir)
	var total int64
	for _, p := range parts {
		info, _ := os.Stat(p)
		total += info.Size()
	}
	if total > maxSize {
		t.Fatalf("%d files, %d bytes", len(parts), total)
	}
	last := at(79999).Time
	if got, _ := Between(dir, last.Add(-time.Minute), last); len(got) != 13 {
		t.Fatalf("the newest minute has %d snapshots", len(got))
	}
}

func TestSurvivesATornLine(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	b.Add(at(0))
	b.file.WriteString(`{"time":"2026-12-22T12:00:05Z","cores":8,"cp`)
	b.Close()
	b, _ = Open(dir) // started again after the power failure
	b.Add(at(2))
	b.Close()
	if got, err := Between(dir, noon, noon.Add(time.Hour)); err != nil || len(got) != 2 {
		t.Fatalf("%d snapshots, %v", len(got), err)
	}
}

func TestForgetDeletesOnlyItsOwnFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lagbox")
	b, _ := Open(dir)
	b.Add(at(0))
	b.Close()
	other := filepath.Join(dir, "thesis.docx")
	os.WriteFile(other, []byte("x"), 0o600)
	if n, err := Forget(dir); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("deleted a file that it did not write")
	}
	if n, err := Forget(filepath.Join(dir, "missing")); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}

func TestADayFits(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	busy := at(0)
	busy.CPU, busy.Speed, busy.Commit, busy.PageIns, busy.DiskBusy, busy.DiskDelay = 0.5245203093145123, 1.5999542769415611, 0.8895674593988532, 5.592768550264507, 0.005417328500299967, 925361
	busy.Programs = nil
	for _, name := range []string{"Chrome", "Edge", "VS Code", "Windows services", "llama-server"} { // five programs worth a line, all day
		busy.Programs = append(busy.Programs, sample.Program{Name: name, Processes: 12, CPU: 1.2345678901234, Peak: 0.98765432101, Memory: 3456789012, Read: 23456789.0123, Write: 3456789.0123})
	}
	for i := range 24 * 720 {
		busy.Time = at(i).Time
		b.Add(busy)
	}
	b.Close()
	if got, _ := Between(dir, noon, noon.Add(time.Minute)); len(got) != 13 {
		t.Fatalf("the first minute of the day is gone: %d snapshots", len(got))
	}
}

func TestOnlyOneRecorder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lagbox")
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	b.Add(at(0))
	if _, err := Open(dir); err != ErrRecording {
		t.Errorf("a second recorder: %v", err)
	}
	if n, err := Forget(dir); n != 0 || err != ErrRecording {
		t.Errorf("deleted while recording: %d, %v", n, err)
	}
	b.Close()
	if n, err := Forget(dir); n != 1 || err != nil {
		t.Errorf("after it stopped: %d, %v", n, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("something is left: %v", err)
	}
}

func TestTheClockWasSetBack(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	wrong := at(0)
	wrong.Time = noon.Add(8 * time.Hour) // a computer with two systems starts with the wrong time
	b.Add(wrong)
	for i := range 20 {
		b.Add(at(i))
	}
	b.Close()
	if got, err := Between(dir, noon, noon.Add(time.Minute)); err != nil || len(got) != 13 {
		t.Errorf("%d snapshots, %v", len(got), err)
	}
}

func TestGoesOnAfterAFullDisk(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	b.Add(at(0))
	good := b.file
	b.file, _ = os.Open(good.Name()) // cannot be written to
	if err := b.Add(at(1)); err == nil {
		t.Fatal("did not notice")
	}
	b.file.Close()
	b.file, b.torn = good, true // as if half a line had been written
	good.WriteString(`{"time":"2026-12-22T12:00:05Z","co`)
	for i := 2; i < 5; i++ {
		if err := b.Add(at(i)); err != nil {
			t.Fatal(err)
		}
	}
	b.Close()
	if got, err := Between(dir, noon, noon.Add(time.Minute)); err != nil || len(got) != 4 {
		t.Errorf("%d snapshots, %v", len(got), err)
	}
	if parts, _ := list(dir); len(parts) != 1 {
		t.Errorf("a full disk used up %d files, and each one pushes out an old one", len(parts))
	}
}

func TestDamagedAndHostileRecords(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	evil := at(0)
	evil.Programs[0].Name = "x\x1b]0;you have been hacked\x07\x1b[2J"
	evil.Hung = []string{"y\x1b[2J"}
	b.Add(evil)
	b.file.WriteString("null\n[]\n{}\n\x00\x00\x00\n{\"time\":\"2026-12-22T12:00:10Z\",\"cores\":0,\"memTotal\":5}\n")
	b.Close()
	got, err := Between(dir, noon, noon.Add(time.Minute))
	if err != nil || len(got) != 1 {
		t.Fatalf("%d snapshots, %v", len(got), err)
	}
	if name := got[0].Programs[0].Name + got[0].Hung[0]; strings.ContainsAny(name, "\x1b\x07") {
		t.Errorf("%q reaches the screen", name)
	}
}

func TestClearGoesOnWithAnEmptyRecord(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "settings.json")
	os.WriteFile(other, []byte("{}"), 0o600)
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for i := range 3 {
		b.Add(at(i))
	}
	if err := b.Clear(); err != nil {
		t.Fatal(err)
	}
	b.Add(at(9))
	got, err := Between(dir, at(0).Time, at(100).Time)
	if err != nil || len(got) != 1 || !got[0].Time.Equal(at(9).Time) {
		t.Errorf("%v %v", got, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("deleted a file that is not part of the record")
	}
}

func TestWritingInTheBackground(t *testing.T) {
	dir := t.TempDir()
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reports := 0
	w := b.InBackground(func(err error) {
		if reports++; err != nil {
			t.Error(err)
		}
	})
	w.Add(at(0))
	w.Add(at(1))
	if err := w.Clear(); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		w.Add(at(i + 5))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := Between(dir, at(0).Time, at(100).Time)
	if err != nil || len(got) != 20 || !got[0].Time.Equal(at(5).Time) || reports < 20 {
		t.Errorf("%d snapshots, %d reports, %v", len(got), reports, err)
	}
	if b, err = Open(dir); err != nil { // the lock is gone
		t.Fatal(err)
	}
	b.Close()
}

func TestAWriterThatIsStuckDoesNotStopTheOthers(t *testing.T) {
	w := &Writer{queue: make(chan sample.Snapshot, waiting)} // nobody writes
	start := time.Now()
	for i := range 3 * waiting {
		w.Add(at(i))
	}
	if took := time.Since(start); took > time.Second || len(w.queue) != waiting {
		t.Errorf("%v, %d waiting", took, len(w.queue))
	}
}

// Found by a reviewer: every start made a new file, and only twenty of them are kept.
func TestManyStartsLoseNothing(t *testing.T) {
	dir := t.TempDir()
	begin := time.Now().Add(-time.Hour).Round(time.Second)
	const starts = 30
	for i := range starts {
		b, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		s := snapshot(begin.Add(time.Duration(i) * time.Minute))
		if err := b.Add(s); err != nil {
			t.Fatal(err)
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
		if i == 10 { // the power failed in the middle of a line
			parts, _ := list(dir)
			f, err := os.OpenFile(parts[len(parts)-1], os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			f.WriteString(`{"time":"2026-`)
			f.Close()
		}
	}
	got, err := Between(dir, begin.Add(-time.Minute), time.Now())
	if parts, _ := list(dir); err != nil || len(got) != starts || len(parts) != 1 {
		t.Errorf("%d of %d snapshots in %d files, %v", len(got), starts, len(parts), err)
	}
}

func TestAnOldFileIsNotContinued(t *testing.T) {
	dir := t.TempDir()
	for _, at := range []time.Time{time.Now().Add(-25 * time.Hour), time.Now().Add(-time.Minute)} {
		b, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		b.Add(snapshot(at))
		b.Close()
	}
	if parts, _ := list(dir); len(parts) != 2 {
		t.Errorf("%d files: what is older than a day could never be deleted", len(parts))
	}
}

// A time from the clock of the program also counts the seconds since it was started. With
// those, nobody would ever notice that the clock on the wall was set back.
func TestFilesFollowTheClockOnTheWall(t *testing.T) {
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.Add(snapshot(time.Now())); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.from.String(), "m=") {
		t.Error("the beginning of the file has a monotonic time")
	}
}

func TestNothingFromAFileReachesTheTerminal(t *testing.T) {
	dir := t.TempDir()
	b, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const evil = "\x1b]0;evil\x07"
	s := snapshot(time.Now())
	s.Programs = []sample.Program{{Name: "a" + evil, By: "b" + evil, CPU: 2}}
	s.Hung, s.Blocked, s.Drive = []string{evil}, []string{evil}, &sample.Drive{Failing: evil}
	if err := b.Add(s); err != nil {
		t.Fatal(err)
	}
	b.Close()
	got, err := Between(dir, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatal(len(got), err)
	}
	if text := fmt.Sprintf("%+v %+v", got[0], *got[0].Drive); strings.ContainsAny(text, "\x1b\x07") {
		t.Errorf("%q", text)
	}
}

// A new battery on the mainboard, and the clock is two days early or two days late.
func TestTheOpenFileIsNeverDeleted(t *testing.T) {
	now := noon
	name := func(at time.Time) string { return fmt.Sprintf("%s%020d%s", prefix, at.UnixNano(), packed) }
	size := func(string) int64 { return partSize }
	var parts []string
	own := name(now)
	parts = append(parts, own)
	for i := range 23 { // all of them from the future
		parts = append(parts, name(now.Add(48*time.Hour+time.Duration(i)*time.Hour)))
	}
	gone := tooMuch(parts, size, own, now)
	if len(gone) != 4 || slices.Contains(gone, own) || gone[0] != parts[1] {
		t.Errorf("%q", gone)
	}
	recent := name(now.Add(-time.Hour))
	parts = append([]string{recent}, parts...)
	if gone := tooMuch(parts, size, own, now); len(gone) != 5 || slices.Contains(gone, recent) {
		t.Errorf("deleted what was recorded an hour ago: %q", gone)
	}
	old, older := name(now.Add(-30*time.Hour)), name(now.Add(-40*time.Hour))
	if gone := tooMuch([]string{older, old, recent, own}, size, own, now); len(gone) != 1 || gone[0] != older {
		t.Errorf("%q", gone) // the end of old may be younger than a day
	}
}

// Found by a reviewer: with many busy programs, only 16 hours were left of the 24.
func TestADayOfABusyComputerFits(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	const day = 24 * 60 * 60 / 5
	for i := range day + 500 {
		s := at(i)
		s.Programs = nil
		for n := range 12 {
			s.Programs = append(s.Programs, sample.Program{Name: fmt.Sprint("busy program ", n), Processes: 3 + i%5, CPU: 0.3 + float64((i*7+n*13)%100)/50, Peak: 0.5, Memory: 1<<30 + uint64(i%977)<<20, Read: float64((i*31+n)%9000) * 1e4, Requests: float64(1000 + i*17%5000), By: "Shell"})
		}
		if err := b.Add(s); err != nil {
			t.Fatal(err)
		}
	}
	b.Close()
	last := at(day + 499).Time
	got, err := Between(dir, last.Add(-24*time.Hour), last)
	parts, _ := list(dir)
	total := int64(0)
	for _, p := range parts {
		info, _ := os.Stat(p)
		total += info.Size()
	}
	if err != nil || len(got) != day+1 || total > maxSize {
		t.Errorf("%d of %d snapshots, %d bytes in %d files, %v", len(got), day+1, total, len(parts), err)
	}
	t.Logf("%d KB in %d files", total>>10, len(parts))
}

// The power can fail between any two steps of packing.
func TestPackingIsInterrupted(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	for i := range 40 {
		b.Add(at(i))
	}
	b.Close()
	parts, _ := list(dir)
	text, _ := os.ReadFile(parts[0])
	if err := pack(parts[0]); err != nil {
		t.Fatal(err)
	}
	all := func(what string) {
		t.Helper()
		if got, err := Between(dir, noon.Add(-time.Hour), noon.Add(time.Hour)); err != nil || len(got) != 40 {
			t.Errorf("%s: %d snapshots, %v", what, len(got), err)
		}
	}
	all("packed")
	os.WriteFile(parts[0], text, 0o600) // the old one was not removed yet
	all("both")
	os.WriteFile(parts[0]+".gz"+halfway, text[:50], 0o600) // and another one was never finished
	all("both, and a half one")
	os.WriteFile(parts[0]+".gz", []byte("damaged"), 0o600)
	os.Remove(parts[0])
	if got, err := Between(dir, noon.Add(-time.Hour), noon.Add(time.Hour)); err != nil || len(got) != 0 {
		t.Errorf("damaged: %d snapshots, %v", len(got), err)
	}
	if n, err := Forget(dir); err != nil || n != 1 {
		t.Error(n, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("%d files are left", len(left))
	}
}

func TestARecordWithoutTheSizeOfMemory(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	s := at(0)
	s.MemTotal, s.MemFree = 0, 0
	b.Add(s)
	b.Close()
	if got, err := Between(dir, noon.Add(-time.Minute), noon.Add(time.Minute)); len(got) != 1 {
		t.Errorf("%d snapshots, %v", len(got), err)
	}
}

// Somebody reads the record while its files are being packed.
func TestReadingWhilePacking(t *testing.T) {
	dir := t.TempDir()
	b, _ := Open(dir)
	for i := range 200 {
		b.Add(at(i))
	}
	b.Close()
	parts, _ := list(dir)
	text, _ := os.ReadFile(parts[0])
	done := make(chan bool)
	go func() {
		defer close(done)
		for range 60 {
			pack(parts[0])
			os.WriteFile(parts[0]+".again", text, 0o600)
			os.Rename(parts[0]+".again", parts[0])
		}
	}()
	for reads := 0; ; reads++ {
		if got, err := Between(dir, noon.Add(-time.Hour), noon.Add(time.Hour)); err != nil || len(got) != 200 {
			t.Fatalf("read %d: %d snapshots, %v", reads, len(got), err)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}
