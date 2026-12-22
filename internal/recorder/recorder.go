// Package recorder is the black box: it keeps the last day of snapshots in a folder that
// belongs to the user and that never grows past a fixed size.
package recorder

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

const (
	partSize = 1 << 20       // one file; when it is full, it is packed and a new one is started
	maxSize  = 20 * partSize // of all files together. Packed, a day takes 2 to 4 MB
	maxAge   = 24 * time.Hour
	prefix   = "box-"
	plain    = ".jsonl"
	packed   = plain + ".gz"
	halfway  = ".new" // at the end of a name while the file is being written
	lockName = "lock"
)

// ErrRecording means that another lagbox is writing the record.
var ErrRecording = errors.New("another lagbox is already recording")

type Box struct {
	dir  string
	lock io.Closer
	file *os.File
	size int64
	from time.Time // the first snapshot in this file
	torn bool      // the last line was cut off, for example because the disk is full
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
	now := s.Time.Round(0) // by the clock on the wall, as in the names of the files
	if b.file == nil {
		b.resume(now)
	}
	// Somebody may have set the clock back. A file never holds anything that is older
	// than its name says, because it would not be found there.
	if b.file == nil || b.size+int64(len(line)) > partSize || now.Before(b.from) {
		if err := b.next(now); err != nil {
			return err
		}
	}
	if b.torn {
		line = append([]byte{'\n'}, line...)
	}
	n, err := b.file.Write(append(line, '\n'))
	b.size += int64(n)
	b.torn = err != nil && (n > 0 || b.torn)
	return err
}

// resume goes on with the newest file, if it can. Otherwise somebody who starts lagbox
// twenty times a day would soon have twenty tiny files, and lose everything before them.
func (b *Box) resume(now time.Time) {
	parts, err := list(b.dir)
	if err != nil || len(parts) == 0 {
		return
	}
	newest := parts[len(parts)-1]
	from := started(newest)
	if from.After(now) || now.Sub(from) > maxAge || strings.HasSuffix(newest, packed) {
		return
	}
	f, err := os.OpenFile(newest, os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return
	}
	last := []byte{'\n'}
	if info.Size() > 0 {
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			f.Close()
			return
		}
	}
	b.file, b.size, b.from, b.torn = f, info.Size(), from, last[0] != '\n'
}

func (b *Box) next(now time.Time) error {
	b.closeFile()
	if err := os.MkdirAll(b.dir, 0o700); err != nil { // somebody may have tidied up
		return err
	}
	name := fmt.Sprintf("%s%020d%s", prefix, now.UnixNano(), plain)
	f, err := os.OpenFile(filepath.Join(b.dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	b.file, b.size, b.from, b.torn = f, 0, now, false
	parts, err := list(b.dir)
	if err != nil {
		return err
	}
	for i, p := range parts {
		if p != f.Name() && strings.HasSuffix(p, plain) && pack(p) == nil {
			parts[i] = p + ".gz"
		}
	}
	size := func(path string) int64 {
		if info, err := os.Stat(path); err == nil {
			return info.Size()
		}
		return 0
	}
	for _, p := range tooMuch(parts, size, f.Name(), now) {
		os.Remove(p)
	}
	return nil
}

// pack makes a full file about ten times smaller. The old one is removed only when the new
// one is complete, so a power failure leaves one of them, or both.
func pack(path string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fresh := path + ".gz" + halfway
	f, err := os.OpenFile(fresh, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	_, err = z.Write(text)
	if err = errors.Join(err, z.Close(), f.Sync(), f.Close()); err == nil {
		err = os.Rename(fresh, path+".gz")
	}
	if err != nil {
		os.Remove(fresh)
		return err
	}
	return os.Remove(path)
}

// tooMuch chooses the files that have to go, but never the one that is written to: when
// the clock was set back, that one looks like the oldest. What comes from the future goes
// first, because the clock was wrong when it was written.
func tooMuch(parts []string, size func(path string) int64, own string, now time.Time) []string {
	var out, future, past []string
	total := int64(partSize) // what the open file will take
	for i, p := range parts {
		if p != own {
			total += size(p)
		}
		switch {
		case p == own:
		case i+1 < len(parts) && now.Sub(started(parts[i+1])) > maxAge:
			out = append(out, p)
			total -= size(p)
		case started(p).After(now):
			future = append(future, p)
		default:
			past = append(past, p)
		}
	}
	for _, p := range append(future, past...) {
		if total <= maxSize {
			break
		}
		out = append(out, p)
		total -= size(p)
	}
	return out
}

// Clear deletes everything recorded so far and goes on with an empty record.
func (b *Box) Clear() error {
	err := b.closeFile()
	parts, failed := list(b.dir)
	err = errors.Join(err, failed)
	for _, p := range append(leftovers(b.dir), parts...) {
		err = errors.Join(err, os.Remove(p))
	}
	return err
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
		traffic := p.Read + p.Write
		if p.CPU >= 0.25 || p.GPU >= 0.25 || traffic >= 2<<20 || s.DiskBusy > 0.5 && traffic >= 0.2*(s.DiskRead+s.DiskWrite) || float64(p.Memory) >= 0.05*float64(s.MemTotal) ||
			p.Faults >= 100 || p.Requests >= 1000 || p.Ports > 0 || s.CommitLimit > 0 && s.Commit > 0.9 && p.Reserved >= s.CommitLimit/20 {
			p.GPU = short(p.GPU)
			p.CPU, p.Peak, p.Memory = short(p.CPU), short(p.Peak), p.Memory>>20<<20
			p.Read, p.Write = tens(p.Read), tens(p.Write)
			p.Faults, p.Reserved, p.Requests = math.Round(p.Faults), p.Reserved>>20<<20, math.Round(p.Requests)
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
	s.DiskRead, s.DiskWrite, s.BestWrite = tens(s.DiskRead), tens(s.DiskWrite), tens(s.BestWrite)
	s.Drivers, s.Stolen, s.Resent = short(s.Drivers), short(s.Stolen), short(s.Resent)
	s.Fetch, s.UsualFetch, s.Thrash = math.Round(s.Fetch), math.Round(s.UsualFetch), math.Round(s.Thrash)
	s.WriteSize, s.Sent = math.Round(s.WriteSize), math.Round(s.Sent)
	if s.Ports = short(s.Ports); s.Ports < 0.1 { // as good as none
		s.Ports = 0
	}
	if s.Power != nil {
		p := *s.Power // a copy, because the reader may still use its own
		p.Limit, p.Hot, p.Cap, p.Best = short(p.Limit), short(p.Hot), short(p.Cap), short(p.Best)
		p.Heat, p.Watts, p.MaxWatts = math.Round(p.Heat), math.Round(p.Watts*10)/10, math.Round(p.MaxWatts*10)/10
		s.Power = &p
	}
	s.Blocked = s.Blocked[:min(len(s.Blocked), 5)]
	return s
}

// tens rounds bytes to tens of kilobytes.
func tens(x float64) float64 { return math.Round(x/1e4) * 1e4 }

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
		for try := 0; err != nil && try < 20 && strings.HasSuffix(p, plain); try++ { // it may just be being packed
			if f, err = os.Open(p + ".gz"); err == nil {
				p += ".gz"
				break
			}
			time.Sleep(5 * time.Millisecond)
			f, err = os.Open(p)
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue // the recorder has just removed it
		}
		if err != nil {
			return nil, err
		}
		var text io.Reader = f
		if strings.HasSuffix(p, packed) {
			if text, err = gzip.NewReader(f); err != nil { // damaged; the others are still good
				f.Close()
				continue
			}
		}
		lines := bufio.NewScanner(text)
		lines.Buffer(nil, partSize)
		for lines.Scan() {
			var s sample.Snapshot
			if json.Unmarshal(lines.Bytes(), &s) != nil || s.Time.Before(from) || s.Time.After(to) || s.Cores <= 0 {
				continue
			}
			harmless(&s)
			out = append(out, s)
		}
		f.Close()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, nil
}

// harmless cleans every text that ends up on a screen: nothing from a file may take over
// the terminal.
func harmless(s *sample.Snapshot) {
	for i := range s.Programs {
		s.Programs[i].Name, s.Programs[i].By = sample.Printable(s.Programs[i].Name), sample.Printable(s.Programs[i].By)
	}
	for _, names := range [][]string{s.Hung, s.Blocked} {
		for i := range names {
			names[i] = sample.Printable(names[i])
		}
	}
	if s.Drive != nil {
		s.Drive.Failing = sample.Printable(s.Drive.Failing)
	}
}

// Forget deletes the record and nothing else, even if somebody put other files there.
// It refuses while a recorder is running, which would go on writing.
func Forget(dir string) (int, error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	path := filepath.Join(dir, lockName)
	held, err := lock(path)
	if err != nil {
		return 0, err
	}
	defer func() {
		unlock(held, path)
		os.Remove(dir) // succeeds only when the folder is empty
	}()
	parts, err := list(dir)
	if err != nil {
		return 0, err
	}
	for _, p := range append(leftovers(dir), parts...) {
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
	for _, e := range entries { // in the order of their names, so the plain one comes before the packed one
		if name := e.Name(); e.Type().IsRegular() && strings.HasPrefix(name, prefix) && (strings.HasSuffix(name, plain) || strings.HasSuffix(name, packed)) {
			path := filepath.Join(dir, name)
			if n := len(parts); n > 0 && path == parts[n-1]+".gz" {
				continue // the same again, because the power failed between two steps
			}
			parts = append(parts, path)
		}
	}
	return parts, nil
}

// leftovers are files that were never finished, and packed ones that exist twice.
func leftovers(dir string) []string {
	found, _ := filepath.Glob(filepath.Join(dir, prefix+"*"+plain+"*"))
	parts, _ := list(dir)
	return slices.DeleteFunc(found, func(p string) bool {
		return slices.Contains(parts, p) || !strings.HasSuffix(p, packed) && !strings.HasSuffix(p, packed+halfway)
	})
}

// Writer writes the record in the background. While memory is full, the disk is full of
// pages, and a single write can wait for half a minute. Measuring has to go on.
type Writer struct {
	box    *Box
	queue  chan sample.Snapshot
	clear  chan chan error
	stop   chan struct{}
	done   chan error
	report func(error)
}

const waiting = 240 // snapshots, twenty minutes

// InBackground hands the box over to a writer. Report is called after every write, with
// nil when it went well.
func (b *Box) InBackground(report func(error)) *Writer {
	w := &Writer{b, make(chan sample.Snapshot, waiting), make(chan chan error), make(chan struct{}), make(chan error, 1), report}
	go w.run()
	return w
}

func (w *Writer) run() {
	// What the system keeps in memory is gone when somebody holds the power button, and that
	// is just what people do when a computer does not respond any more.
	const safe = 30 * time.Second
	var synced time.Time
	for {
		select {
		case s := <-w.queue:
			err := w.box.Add(s)
			if now := time.Now(); err == nil && now.Sub(synced) >= safe {
				err, synced = w.box.file.Sync(), now
			}
			w.report(err)
		case answer := <-w.clear:
			for len(w.queue) > 0 { // these belong to what is to be forgotten
				<-w.queue
			}
			answer <- w.box.Clear()
		case <-w.stop:
			for len(w.queue) > 0 {
				w.report(w.box.Add(<-w.queue))
			}
			w.done <- w.box.Close()
			return
		}
	}
}

// Add never waits. If nothing could be written for twenty minutes, new snapshots get lost.
func (w *Writer) Add(s sample.Snapshot) {
	select {
	case w.queue <- s:
	default:
	}
}

// Clear deletes everything recorded so far, also what has not been written yet.
func (w *Writer) Clear() error {
	answer := make(chan error)
	w.clear <- answer
	return <-answer
}

// Close writes what is left.
func (w *Writer) Close() error {
	close(w.stop)
	return <-w.done
}
