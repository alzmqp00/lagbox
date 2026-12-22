package diagnose

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// Mean combines snapshots into the one that a verdict is about.
func Mean(s []sample.Snapshot) sample.Snapshot { return average(s) }

// average combines snapshots. Values that the system did not report stay unknown.
func average(s []sample.Snapshot) sample.Snapshot {
	out := s[len(s)-1]
	out.Deep = deepAverage(s)
	mean := func(get func(sample.Snapshot) float64) float64 {
		sum, n := 0.0, 0
		for _, x := range s {
			if v := get(x); v >= 0 {
				sum += v
				n++
			}
		}
		if n == 0 {
			return -1
		}
		return sum / float64(n)
	}
	out.CPU = mean(func(x sample.Snapshot) float64 { return x.CPU })
	out.Speed = mean(func(x sample.Snapshot) float64 { return x.Speed })
	out.Commit = mean(func(x sample.Snapshot) float64 { return x.Commit })
	out.PageIns = mean(func(x sample.Snapshot) float64 { return x.PageIns })
	out.PageOuts = mean(func(x sample.Snapshot) float64 { return x.PageOuts })
	out.GPU = mean(func(x sample.Snapshot) float64 { return x.GPU })
	// The busiest disk can be another one in each snapshot. What two disks did does not fit
	// together, so take the one that was busy the most.
	busy := map[string]float64{}
	for _, x := range s {
		if busy[x.Disk] += max(x.DiskBusy, 0); busy[x.Disk] > busy[out.Disk] {
			out.Disk = x.Disk
		}
	}
	ofThatDisk := func(get func(sample.Snapshot) float64) func(sample.Snapshot) float64 {
		return func(x sample.Snapshot) float64 {
			if x.Disk != out.Disk {
				return -1
			}
			return get(x)
		}
	}
	out.DiskRead = mean(ofThatDisk(func(x sample.Snapshot) float64 { return x.DiskRead }))
	out.DiskWrite = mean(ofThatDisk(func(x sample.Snapshot) float64 { return x.DiskWrite }))
	out.DiskBusy = mean(func(x sample.Snapshot) float64 { return x.DiskBusy })
	if out.DiskDelay = time.Duration(mean(ofThatDisk(func(x sample.Snapshot) float64 {
		if x.DiskDelay == 0 { // nobody asked for anything, so nobody was served quickly either
			return -1
		}
		return float64(x.DiskDelay)
	}))); out.DiskDelay < 0 && out.DiskBusy >= 0 {
		out.DiskDelay = 0
	}
	out.Late = time.Duration(max(mean(func(x sample.Snapshot) float64 {
		if x.Late == 0 {
			return -1
		}
		return float64(x.Late)
	}), 0))
	out.Slower = max(mean(func(x sample.Snapshot) float64 {
		if x.Slower == 0 {
			return -1
		}
		return x.Slower
	}), 0)
	var alarms []int
	for _, x := range s {
		alarms = append(alarms, x.Alarm)
	}
	slices.Sort(alarms)
	out.Alarm = alarms[len(alarms)/2]

	out.Pressure = nil
	var p sample.Pressure
	known := 0.0
	for _, x := range s {
		if x.Pressure != nil {
			p.CPU, p.Memory, p.Disk = p.CPU+x.Pressure.CPU, p.Memory+x.Pressure.Memory, p.Disk+x.Pressure.Disk
			known++
		}
	}
	if known > 0 {
		out.Pressure = &sample.Pressure{CPU: p.CPU / known, Memory: p.Memory / known, Disk: p.Disk / known}
	}
	out.MemFree = uint64(max(mean(func(x sample.Snapshot) float64 { return float64(x.MemFree) }), 0))

	out.Worst, out.Hung = 0, nil
	stuck := map[string]int{}
	for _, x := range s {
		out.Worst = max(out.Worst, x.Worst)
		for _, name := range x.Hung {
			stuck[name]++
		}
	}
	for name, times := range stuck {
		if 2*times > len(s) {
			out.Hung = append(out.Hung, name)
		}
	}
	sort.Strings(out.Hung)

	sums := map[string]*sample.Program{}
	for _, x := range s {
		for _, p := range x.Programs {
			t := sums[p.Name]
			if t == nil {
				t = &sample.Program{Name: p.Name}
				sums[p.Name] = t
			}
			t.CPU += p.CPU
			t.Peak += p.Peak
			t.GPU += p.GPU
			t.Faults += p.Faults
			t.Requests += p.Requests
			if p.By != "" {
				t.By = p.By
			}
			t.Reserved = max(t.Reserved, p.Reserved)
			t.Read += p.Read
			t.Write += p.Write
			t.Memory = max(t.Memory, p.Memory)
			t.Full = max(t.Full, p.Full)
			t.Ports = max(t.Ports, p.Ports)
			t.Processes = max(t.Processes, p.Processes)
		}
	}
	out.Programs = nil
	n := float64(len(s)) // a program that was only there for a moment counts less
	for _, p := range sums {
		p.CPU, p.Peak, p.Read, p.Write, p.GPU, p.Faults, p.Requests = p.CPU/n, p.Peak/n, p.Read/n, p.Write/n, p.GPU/n, p.Faults/n, p.Requests/n
		out.Programs = append(out.Programs, *p)
	}
	sort.Slice(out.Programs, func(i, j int) bool { return out.Programs[i].Name < out.Programs[j].Name })
	return out
}

// deepAverage combines the values that only some snapshots know. Zero is unknown.
func deepAverage(s []sample.Snapshot) sample.Deep {
	out := s[len(s)-1].Deep
	mean := func(get func(sample.Snapshot) float64) float64 {
		sum, n := 0.0, 0
		for _, x := range s {
			if v := get(x); v > 0 {
				sum, n = sum+v, n+1
			}
		}
		return sum / float64(max(n, 1))
	}
	share := func(get func(sample.Snapshot) float64) float64 { // here zero is a value like any other
		sum := 0.0
		for _, x := range s {
			sum += get(x)
		}
		return sum / float64(len(s))
	}
	out.Drivers = share(func(x sample.Snapshot) float64 { return x.Drivers })
	out.Stolen = share(func(x sample.Snapshot) float64 { return x.Stolen })
	out.Thrash = share(func(x sample.Snapshot) float64 { return x.Thrash })
	out.Fetch = mean(func(x sample.Snapshot) float64 { return x.Fetch })
	out.WriteSize = mean(func(x sample.Snapshot) float64 { return x.WriteSize })
	out.Sent = share(func(x sample.Snapshot) float64 { return x.Sent })
	out.Killed = 0
	for _, x := range s {
		out.Killed += x.Killed
	}
	out.Ports = share(func(x sample.Snapshot) float64 { return x.Ports })
	out.Resent = 0
	if out.Sent > 0 { // a packet of a quiet second must not count as much as one of a busy second
		out.Resent = share(func(x sample.Snapshot) float64 { return x.Sent * x.Resent }) / out.Sent
	}
	stuck := map[string]int{}
	for _, x := range s {
		for _, name := range x.Blocked {
			stuck[name]++
		}
	}
	out.Blocked = nil
	for name, times := range stuck {
		if 2*times > len(s) {
			out.Blocked = append(out.Blocked, name)
		}
	}
	slices.SortFunc(out.Blocked, strings.Compare)

	out.Power, out.Drive, out.Card = nil, nil, nil
	var p sample.Power
	for _, x := range s {
		if x.Power != nil {
			p = *x.Power // settings: the latest counts
			out.Power = &p
		}
		if x.Drive != nil && (out.Drive == nil || out.Drive.Failing == "") {
			d := *x.Drive
			d.Slowing = d.Slowing || out.Drive != nil && out.Drive.Slowing
			out.Drive = &d
		}
		if x.Card != nil {
			out.Card = x.Card
		}
	}
	if out.Power != nil {
		of := func(get func(sample.Power) float64) func(sample.Snapshot) float64 {
			return func(x sample.Snapshot) float64 {
				if x.Power == nil {
					return 0
				}
				return get(*x.Power)
			}
		}
		p.Limit = mean(of(func(p sample.Power) float64 { return p.Limit }))
		p.Hot = share(of(func(p sample.Power) float64 { return p.Hot }))
		p.Heat = mean(of(func(p sample.Power) float64 { return p.Heat }))
		p.Watts = mean(of(func(p sample.Power) float64 { return p.Watts }))
	}
	return out
}

// Remember tells new snapshots what is usual on this computer, from an older record of
// it, when they are too few to know themselves.
