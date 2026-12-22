package sample

import (
	"fmt"
	"time"
)

// Usual remembers how fast this computer was a short while ago. Some slowdowns can only
// be seen by comparing: whether 2.6 GHz is slow depends on what it reached before.
type Usual struct {
	fetch  float64
	energy string   // whether it ran on its battery or saved energy at that time
	seen   int      // how many snapshots of a working computer that is based on
	speeds []moment // clock while the processor was full
	writes []moment // bytes per second while the disk was full
	disk   string   // which one that was
}

type moment struct {
	at    time.Time
	value float64
}

const (
	recent = 10 * time.Minute
	// Whoever starts lagbox while something is slow must not teach it that slow is
	// usual. So it needs to have seen a while of work, or a value that is good anywhere.
	enough    = 60
	goodFetch = 100 // nanoseconds
)

// Learn takes in one snapshot.
func (u *Usual) Learn(s Snapshot) {
	if p := s.Power; p != nil {
		// The memory runs slower on purpose when energy is short, and nobody has caused that.
		if energy := fmt.Sprint(p.Battery, p.Saving); energy != u.energy {
			u.energy, u.fetch, u.seen = energy, 0, 0
		}
	}
	if s.Fetch > 0 && s.CPU >= 0.15 { // a resting computer is slow on purpose
		u.seen++
		if u.fetch == 0 || s.Fetch < u.fetch {
			u.fetch = s.Fetch
		}
	}
	if s.CPU >= 0.85 && s.Speed > 0 {
		u.speeds = keep(u.speeds, moment{s.Time, s.Speed})
	}
	if s.Disk != u.disk {
		u.disk, u.writes = s.Disk, nil // another disk has another speed
	}
	if s.DiskBusy >= 0.85 && s.DiskWrite > 0 {
		u.writes = keep(u.writes, moment{s.Time, s.DiskWrite})
	}
}

// keep adds a moment and forgets the ones that are too old, or smaller than the new one
// and so of no use any more.
func keep(all []moment, m moment) []moment {
	out := all[:0]
	for _, x := range all {
		if x.value > m.value && m.at.Sub(x.at) <= recent {
			out = append(out, x)
		}
	}
	return append(out, m)
}

// Fill writes down what is usual next to what was measured.
func (u *Usual) Fill(s *Snapshot) {
	best := func(all []moment) float64 { // the first one is the largest
		if len(all) == 0 || s.Time.Sub(all[0].at) > recent {
			return 0
		}
		return all[0].value
	}
	s.UsualFetch = 0
	if u.seen >= enough || u.fetch <= goodFetch {
		s.UsualFetch = u.fetch
	}
	s.BestWrite = best(u.writes)
	if s.Power != nil {
		s.Power.Best = best(u.speeds)
	}
}
