// Package sample takes snapshots of what a computer is busy with.
//
// It reads counters that every user may read. It never opens another program,
// and it keeps nothing but program names and numbers: command lines, window
// titles and file names can contain secrets.
package sample

import (
	"sort"
	"time"
)

// Program is everything that runs under one name. A browser with forty
// processes is one program, because that is what a person can close.
type Program struct {
	Name      string  `json:"name"`
	Processes int     `json:"processes"`
	CPU       float64 `json:"cpu"`                // in cores: 1.0 is one core at full load
	Peak      float64 `json:"peak"`               // its busiest single thread, in cores; the busiest process where threads are unknown
	Full      int     `json:"full,omitempty"`     // threads that keep a core busy; 0 where threads are unknown
	Memory    uint64  `json:"memory"`             // bytes that nobody else can use
	Read      float64 `json:"read,omitempty"`     // bytes per second. On Windows also what comes from the cache in memory
	Write     float64 `json:"write,omitempty"`    // or from another program, so compare it with what the disk did
	GPU       float64 `json:"gpu,omitempty"`      // 0 to 1, its part of the busiest engine of the graphics card
	Faults    float64 `json:"faults,omitempty"`   // pages per second that it had to wait for because they were not in memory
	Reserved  uint64  `json:"reserved,omitempty"` // bytes that the system has promised it, used or not
	Requests  float64 `json:"requests,omitempty"` // per second, everything that it asked of files, disks and devices
	Ports     int     `json:"ports,omitempty"`    // for connections, only while they are getting scarce
	By        string  `json:"by,omitempty"`       // the program that started it, when that is another one worth naming
}

// Snapshot is the state of the computer over the interval since the last one.
// A negative value means that the system did not tell us.
type Snapshot struct {
	Time      time.Time     `json:"time"`
	Cores     int           `json:"cores"`
	CPU       float64       `json:"cpu"`   // 0 to 1, all cores together
	Speed     float64       `json:"speed"` // clock relative to the nominal one, 0.4 is slowed down
	MemTotal  uint64        `json:"memTotal"`
	MemFree   uint64        `json:"memFree"`         // available without moving anything to disk
	Zram      bool          `json:"zram,omitempty"`  // the swap space is compressed memory, not a disk
	Alarm     int           `json:"alarm,omitempty"` // what macOS itself says about memory: 1 normal, 2 warning, 4 critical; 0 is unknown
	Commit    float64       `json:"commit"`          // 0 to 1, promised memory including the page file
	PageIns   float64       `json:"pageIns"`         // pages per second that had to come back from disk
	PageOuts  float64       `json:"pageOuts"`        // pages per second that were moved to disk to make room
	DiskBusy  float64       `json:"diskBusy"`        // 0 to 1, the busiest disk
	DiskDelay time.Duration `json:"diskDelay"`
	DiskRead  float64       `json:"diskRead"` // bytes per second that this disk really read
	DiskWrite float64       `json:"diskWrite"`
	Disk      string        `json:"disk,omitempty"`     // which one that is, "D:" or "sdb", if there are several
	GPU       float64       `json:"gpu"`                // 0 to 1, the busiest engine of all graphics cards
	Late      time.Duration `json:"late"`               // how long a program waits for its turn; 0 is unknown
	Worst     time.Duration `json:"worst"`              // the longest single wait, which a mean would hide
	Slower    float64       `json:"slower,omitempty"`   // how many times longer 10 ms of work take than alone; 0 is unknown
	Pressure  *Pressure     `json:"pressure,omitempty"` // nil where the system does not tell
	Programs  []Program     `json:"programs"`
	Hung      []string      `json:"hung,omitempty"` // programs with a window that does not respond
	Deep
}

// Pressure is the share of time, 0 to 1, in which at least one program could not go
// on because it had to wait for something. The Linux kernel measures it. On Windows
// only the wait for memory is known, estimated from the reads and how long they take.
// What is not known is negative.
type Pressure struct {
	CPU    float64 `json:"cpu"`
	Memory float64 `json:"memory"`
	Disk   float64 `json:"disk"`
}

// Reader produces snapshots. The first call after New covers a short interval.
type Reader interface {
	Read() (Snapshot, error)
	Close() error
}

// process is one entry of the process table, before merging.
type process struct {
	id       uint64
	parent   uint64 // the number of the one that started it, which may have ended since
	born     int64  // when it began, in any unit
	name     string
	cpu      float64
	pace     float64 // cores used since it began, only for one that was not there at the last reading
	ended    bool    // it is over, and this is only what it used before
	peak     float64
	full     int
	memory   uint64
	read     float64
	write    float64
	gpu      float64
	faults   float64
	reserved uint64
	shared   uint64 // with others, and most of them have the same name
	requests float64
	ports    int
}

// merge combines processes by name and keeps the ones that matter: the largest
// few by processor time, memory and disk traffic.
func merge(all []process, keep int) []Program {
	byName := map[string]*Program{}
	shared := map[string]uint64{}
	for _, p := range all {
		m := byName[p.name]
		if m == nil {
			m = &Program{Name: p.name}
			byName[p.name] = m
		}
		if !p.ended {
			m.Processes++
		}
		m.CPU += p.cpu
		m.Peak = max(m.Peak, p.peak)
		m.Full += p.full
		m.Memory += p.memory
		if p.shared > shared[p.name] { // once for all of them
			m.Memory += p.shared - shared[p.name]
			shared[p.name] = p.shared
		}
		m.Read += p.read
		m.Write += p.write
		m.GPU += p.gpu
		m.Faults += p.faults
		m.Reserved += p.reserved
		m.Requests += p.requests
		m.Ports += p.ports
	}
	origins(all, byName)
	programs := make([]Program, 0, len(byName))
	for _, p := range byName {
		programs = append(programs, *p)
	}
	chosen := map[string]bool{}
	for _, by := range []func(Program) float64{
		func(p Program) float64 { return p.CPU },
		func(p Program) float64 { return float64(p.Memory) },
		func(p Program) float64 { return p.Read + p.Write },
		func(p Program) float64 { return p.GPU },
		func(p Program) float64 { return p.Faults },
		func(p Program) float64 { return float64(p.Reserved) },
		func(p Program) float64 { return p.Requests },
		func(p Program) float64 { return float64(p.Ports) },
	} {
		sort.Slice(programs, func(i, j int) bool {
			if a, b := by(programs[i]), by(programs[j]); a != b {
				return a > b
			}
			return programs[i].Name < programs[j].Name
		})
		for _, p := range programs[:min(keep, len(programs))] {
			if by(p) > 0 {
				chosen[p.Name] = true
			}
		}
	}
	out := programs[:0]
	for _, p := range programs {
		if chosen[p.Name] {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
