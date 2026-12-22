// Package example invents a day for the tests and the pictures, so that they show nothing
// of anybody's computer. Every lag in it uses numbers that were measured. It is not part
// of the program.
package example

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
)

const gb = 1 << 30

// lag is something that goes wrong for a while, a number of minutes ago.
type lag struct {
	ago, lasts time.Duration
	change     func(*sample.Snapshot)
}

var lags = []lag{
	{52 * time.Minute, 55 * time.Second, func(s *sample.Snapshot) { // thrashing, as on a rented computer: a tenth is still called free
		s.MemFree, s.Commit, s.PageIns, s.PageOuts, s.Thrash = 29*gb/20, 0.95, 24887, 24872, 16000
		s.DiskBusy, s.DiskDelay, s.CPU = 0.93, 700*time.Microsecond, 0.41
		s.Pressure = &sample.Pressure{CPU: -1, Memory: 1, Disk: -1}
		s.Programs = append(s.Programs, sample.Program{Name: "Node.js", CPU: 0.4, Memory: 3 * gb, Reserved: 14 * gb, Faults: 21000})
	}},
	{31 * time.Minute, 4 * time.Minute, func(s *sample.Snapshot) { // a compiler that nobody notices
		s.CPU, s.Slower = 0.97, 1.2
		s.Programs = append(s.Programs, sample.Program{Name: "MSVC", CPU: 14.6, Peak: 1, Full: 12, Memory: gb})
	}},
	{12 * time.Minute, 70 * time.Second, func(s *sample.Snapshot) { // memory traffic, measured with eight threads
		s.CPU, s.Fetch, s.UsualFetch = 0.69, 232, 62
		s.Programs = append(s.Programs, sample.Program{Name: "FFmpeg", CPU: 9.1, Peak: 1, Full: 8, Memory: gb})
	}},
	{5*time.Hour + 20*time.Minute, 90 * time.Second, func(s *sample.Snapshot) {
		s.DiskBusy, s.DiskDelay, s.DiskWrite, s.DiskRead = 1, 60*time.Millisecond, 4e6, 6e7
		s.Programs = append(s.Programs, sample.Program{Name: "Windows antivirus", CPU: 0.8, Memory: gb / 3, Read: 6e7})
	}},
	{7 * time.Hour, 40 * time.Second, func(s *sample.Snapshot) { s.Hung = []string{"Word"} }},
	{9*time.Hour + 10*time.Minute, 2 * time.Minute, func(s *sample.Snapshot) {
		s.CPU, s.Slower = 1, 2.1
		s.Programs = append(s.Programs, sample.Program{Name: "Python", CPU: 15.4, Peak: 1, Full: 15, Memory: 2 * gb})
	}},
}

// WriteDay writes the example into a folder. It ends now.
func WriteDay(folder string) error {
	box, err := recorder.Open(folder)
	if err != nil {
		return err
	}
	defer box.Close()
	now := time.Now()
	r := rand.New(rand.NewPCG(7, 11))
	level, spike := 0.08, 0.0
	for at := now.Add(-23 * time.Hour); at.Before(now); at = at.Add(5 * time.Second) {
		ago := now.Sub(at)
		if ago > 11*time.Hour && ago < 20*time.Hour { // switched off for the night
			continue
		}
		level += (0.09-level)*0.02 + r.NormFloat64()*0.008
		if spike *= 0.6; r.Float64() < 0.025 {
			spike = r.Float64() * 0.45
		}
		used := 7.4 + 1.6*math.Sin(ago.Hours()*1.7) + 0.5*math.Sin(ago.Minutes()/9)
		s := sample.Snapshot{
			Time: at, Cores: 16, CPU: min(max(level, 0.02)+spike, 0.8), Speed: 1.4, MemTotal: 16 * gb, MemFree: uint64((16 - used) * gb), Commit: 0.6, PageIns: 4,
			DiskBusy: max(r.Float64()*0.03, spike*r.Float64()), DiskDelay: 300 * time.Microsecond, DiskWrite: 4e5, DiskRead: 2e5, GPU: 0.06, Late: 400 * time.Microsecond, Worst: time.Millisecond,
			Programs: []sample.Program{{Name: "Edge", CPU: 0.6, Memory: 3 * gb}, {Name: "VS Code", CPU: 0.3, Memory: gb}},
		}
		s.CommitLimit = 24 * gb
		for _, l := range lags {
			if ago <= l.ago && ago > l.ago-l.lasts {
				l.change(&s)
			}
		}
		if err := box.Add(s); err != nil {
			return err
		}
	}
	return nil
}
