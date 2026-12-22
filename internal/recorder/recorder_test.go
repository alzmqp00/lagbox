package recorder

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"lagbox/internal/sample"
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
		busy.Programs = append(busy.Programs, sample.Program{Name: name, Processes: 12, CPU: 1.2345678901234, Peak: 0.98765432101, Memory: 3456789012, IO: 23456789.0123})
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
