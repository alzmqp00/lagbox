// Package recorder is the black box: it keeps the last day of snapshots in a
// folder that only the user can read and that never grows past a fixed size.
package recorder

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"lagbox/internal/sample"
)

const (
	partSize = 1 << 20 // one file; a new one is started when it is full
	maxParts = 20      // so the whole record stays below about 20 MB
	maxAge   = 24 * time.Hour
	prefix   = "box-"
	lockName = "lock"
)

// ErrRecording means that another lagbox is writing the record.
var ErrRecording = errors.New("already recording in another window")

type Box struct {
	dir  string
	lock io.Closer
	file *os.File
	size int64
}

// Folder is where the record of this user lives.
func Folder() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "lagbox"), nil
}

func Open(dir string) (*Box, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	held, err := lock(filepath.Join(dir, lockName))
	if err != nil {
		return nil, err
	}
	return &Box{dir: dir, lock: held}, nil
}

// Add appends one snapshot. A line that is cut off by a power failure is
// ignored when the record is read.
func (b *Box) Add(s sample.Snapshot) error {
	line, err := json.Marshal(small(s))
	if err != nil {
		return err
	}
	if b.file == nil || b.size+int64(len(line)) > partSize {
		if err := b.next(s.Time); err != nil {
			return err
		}
	}
	n, err := b.file.Write(append(line, '\n'))
	b.size += int64(n)
	return err
}

func (b *Box) next(now time.Time) error {
	b.closeFile()
	name := fmt.Sprintf("%s%020d.jsonl", prefix, now.UnixNano())
	f, err := os.OpenFile(filepath.Join(b.dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	b.file, b.size = f, 0
	parts, err := list(b.dir)
	if err != nil {
		return err
	}
	for i := range len(parts) - 1 {
		if i < len(parts)-maxParts || now.Sub(started(parts[i+1])) > maxAge {
			os.Remove(parts[i])
		}
	}
	return nil
}

func (b *Box) Close() error {
	return errors.Join(b.closeFile(), b.lock.Close())
}

func (b *Box) closeFile() error {
	if b.file == nil {
		return nil
	}
	err := b.file.Close()
	b.file = nil
	return err
}

// small keeps the programs that could explain something. Most of the time that
// is none, which is what makes a day fit into a few megabytes.
func small(s sample.Snapshot) sample.Snapshot {
	var keep []sample.Program
	for _, p := range s.Programs {
		if p.CPU >= 0.25 || p.GPU >= 0.25 || p.IO >= 2<<20 || float64(p.Memory) >= 0.05*float64(s.MemTotal) {
			p.GPU = short(p.GPU)
			p.CPU, p.Peak, p.IO, p.Memory = short(p.CPU), short(p.Peak), math.Round(p.IO/1e5)*1e5, p.Memory>>20<<20
			keep = append(keep, p)
		}
	}
	s.Programs = keep
	s.Time = s.Time.Round(time.Millisecond)
	s.Late, s.Worst = s.Late.Round(10*time.Microsecond), s.Worst.Round(10*time.Microsecond)
	s.GPU, s.Slower = short(s.GPU), short(s.Slower)
	if p := s.Pressure; p != nil {
		s.Pressure = &sample.Pressure{CPU: short(p.CPU), Memory: short(p.Memory), Disk: short(p.Disk)}
	}
	s.Hung = s.Hung[:min(len(s.Hung), 5)]
	s.CPU, s.Speed, s.Commit, s.DiskBusy, s.PageIns = short(s.CPU), short(s.Speed), short(s.Commit), short(s.DiskBusy), math.Round(s.PageIns)
	s.PageOuts = math.Round(s.PageOuts)
	return s
}

// short drops digits that nobody measured.
func short(x float64) float64 { return math.Round(x*100) / 100 }

// Between returns what was recorded from one moment to another, oldest first.
func Between(dir string, from, to time.Time) ([]sample.Snapshot, error) {
	parts, err := list(dir)
	if err != nil {
		return nil, err
	}
	var out []sample.Snapshot
	for i, p := range parts {
		if i+1 < len(parts) && started(parts[i+1]).Before(from) || started(p).After(to) {
			continue
		}
		f, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue // the recorder has just removed it
		}
		if err != nil {
			return nil, err
		}
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, partSize)
		for lines.Scan() {
			var s sample.Snapshot
			if json.Unmarshal(lines.Bytes(), &s) == nil && !s.Time.Before(from) && !s.Time.After(to) {
				out = append(out, s)
			}
		}
		f.Close()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, nil
}

// Forget deletes the record and nothing else, even if somebody put other files there.
// It refuses while a recorder is running, which would go on writing.
func Forget(dir string) (int, error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	held, err := lock(filepath.Join(dir, lockName))
	if err != nil {
		return 0, err
	}
	defer func() {
		held.Close()
		os.Remove(filepath.Join(dir, lockName))
		os.Remove(dir) // succeeds only when the folder is empty
	}()
	parts, err := list(dir)
	if err != nil {
		return 0, err
	}
	for _, p := range parts {
		if err := os.Remove(p); err != nil {
			return 0, err
		}
	}
	return len(parts), nil
}

// started reads the time of the first snapshot from the name of a part. The time
// that the file system keeps can be changed by a copy or a backup.
func started(path string) time.Time {
	var n int64
	fmt.Sscanf(filepath.Base(path), prefix+"%d", &n)
	return time.Unix(0, n)
}

func list(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".jsonl") {
			parts = append(parts, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(parts)
	return parts, nil
}
