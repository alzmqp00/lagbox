package recorder

import (
	"os"
	"path/filepath"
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
	if len(parts) > maxParts || total > maxParts*partSize {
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
