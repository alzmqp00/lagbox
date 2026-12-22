package diagnose

import (
	"fmt"
	"os"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// lack is how badly memory is missing.
type lack int

const (
	noLack    lack = iota
	little         // not much is left, but nobody has to wait for it yet
	empty          // nothing is left, and nothing can be moved away, so programs may crash
	spilling       // pages go to the disk, and programs stand still until they are back
	thrashing      // the same, and as many come back as leave: hardly anything moves any more
)

func lackOfMemory(m sample.Snapshot) lack {
	// Windows takes memory away from programs early, so that some of it always counts as
	// free: 13 % on a computer where nothing moved any more. What gives it away is that
	// pages leave and come back at the same time, and that everybody waits for them.
	waits := waitForPages(m) >= waiting
	// Linux counts the pages that were thrown out and needed again at once. From a fast disk
	// each of them comes quickly, but a program that needs thousands does nothing but wait.
	if p := m.Pressure; p != nil && p.CPU >= 0 && m.Thrash >= manyAgain && waitForPages(m) >= waiting/3 {
		waits = true
	}
	if float64(m.MemFree) < 0.25*float64(m.MemTotal) && m.PageIns > paging && m.PageOuts > paging && !m.Zram && waits {
		return thrashing
	}
	switch { // where the system has an opinion of its own, that one counts
	case m.Alarm >= 4:
		return spilling
	case m.Alarm > 1:
		return little
	case m.Alarm == 1:
		return noLack
	}
	free := freeShare(m)
	if free >= 1.5*fullMemory && (m.Commit <= fullCommit || m.CommitLimit > 0) {
		return noLack
	}
	moved := max(m.PageIns, 0) + max(m.PageOuts, 0)
	// A very slow disk moves only a few pages, and everybody waits for them.
	crawls := free < fullMemory/2 && moved > 5 && m.DiskBusy >= busyDisk && m.DiskDelay >= slowDisk
	switch {
	// Pages read from disk prove nothing while memory is free: that is also how every large
	// program is loaded.
	case free < fullMemory && (moved > paging || crawls) && (waits || m.Zram):
		return spilling
	case free < fullMemory/2 && m.Commit > fullCommit:
		return empty
	}
	return little
}

// freeShare is the part of memory that is free. A tenth of 16 GB is little, while a tenth of
// 256 GB is more than most computers have, so from some size on it does not grow any more.
func freeShare(m sample.Snapshot) float64 {
	const enough = 32 << 30
	return float64(m.MemFree) / float64(min(m.MemTotal, enough))
}

func memory(m sample.Snapshot, system string) *Verdict {
	if m.MemTotal == 0 {
		return nil
	}
	how := lackOfMemory(m)
	if how == noLack {
		return nil
	}
	v := &Verdict{Cause: Memory, Facts: []Fact{{"memory free", fmt.Sprintf("%s of %s", Bytes(m.MemFree), Bytes(m.MemTotal)), "over 10%"}}}
	if m.Commit > 0.9 { // below that it is normal and explains nothing
		name := "memory and swap used"
		if system == "Windows" {
			name = "committed memory"
		}
		v.Facts = append(v.Facts, Fact{name, Percent(m.Commit), "under 90%"})
	}
	top := most(m.Programs, func(p sample.Program) float64 { return float64(p.Memory) })
	if greedy := most(m.Programs, func(p sample.Program) float64 { return float64(p.Reserved) }); how == thrashing && greedy != nil && greedy.Reserved > greedy.Memory {
		// The one that wants the most has the least left of it in memory by now.
		wants := *greedy
		wants.Memory = wants.Reserved
		top = &wants
	}
	big := top != nil && float64(top.Memory) >= 0.2*float64(m.MemTotal)
	if big {
		v.Culprit = top.Name
	}
	if how == little {
		v.Mild, v.Weight = true, weighLittleMemory
		v.Headline = "Available memory is low, but nothing is slow yet."
		v.Because = fmt.Sprintf("Only %s of %s is free.", Bytes(m.MemFree), Bytes(m.MemTotal))
		v.Advice = "No action is needed now. Avoid opening many more programs."
		if top != nil {
			v.Because += fmt.Sprintf(" The largest share, %s, is used by %s.", Bytes(top.Memory), top.Name)
		}
		whyMemory(v, m, system)
		return v
	}

	v.Headline = "Your computer is out of memory."
	if m.PageIns >= 0 {
		moved := m.PageIns + max(m.PageOuts, 0)
		v.Facts = append(v.Facts, Fact{"moved to and from disk", Bytes(uint64(moved*float64(pageSize))) + "/s", "near 0"})
	}
	v.Weight = weighMemory + min(max(m.PageIns, 0)/2000, 2) + max(fullMemory-freeShare(m), 0)
	effect := fmt.Sprintf("%s has to use the disk as extra memory, which is many times slower.", system)
	if m.Zram {
		effect = fmt.Sprintf("%s has to compress memory to make room, and that takes time.", system)
	}
	if how == empty {
		effect = "There is almost no memory left, so programs can stop responding or crash."
	}
	switch {
	case top == nil:
		v.Because = effect
		v.Advice = "Close the programs that you do not need."
	case top.Memory > m.MemTotal: // what has been moved away counts as well on macOS
		v.Because = fmt.Sprintf("%s needs %s, and there are only %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, m.MemTotal-m.MemFree, system)
	case big && how == thrashing:
		v.Because = fmt.Sprintf("%s needs %s of the %s in this computer. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, top.Memory, system)
	case big:
		v.Because = fmt.Sprintf("%s holds %s of %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = giveBack(top, top.Memory, system)
	default:
		v.Because = fmt.Sprintf("%s holds %s of %s. %s", top.Name, Bytes(top.Memory), Bytes(m.MemTotal), effect)
		v.Advice = "No single program is the main cause. Close a few that you do not need."
	}
	whyMemory(v, m, system)
	return v
}

// whyMemory adds who waits for the pages that come back, and memory that nobody sees.
func whyMemory(v *Verdict, m sample.Snapshot, system string) {
	if m.Thrash >= paging {
		v.Facts = append(v.Facts, Fact{"removed and needed again", Bytes(uint64(m.Thrash*float64(pageSize))) + "/s", "near 0"})
	}
	if top := most(m.Programs, func(p sample.Program) float64 { return p.Faults }); top != nil && !v.Mild && top.Faults >= paging {
		v.Facts = append(v.Facts, Fact{top.Name, fmt.Sprintf("waits for %.0f pages per second", top.Faults), ""})
	}
	if m.Hidden >= 1<<30 {
		v.Facts = append(v.Facts, Fact{"reserved for hardware", Bytes(m.Hidden), ""})
	}
	top := most(m.Programs, func(p sample.Program) float64 { return float64(p.Memory) })
	if m.Kernel < 2<<30 || float64(m.Kernel) < 0.2*float64(m.MemTotal) || top != nil && top.Memory > m.Kernel {
		return
	}
	v.Culprit = ""
	v.Because = fmt.Sprintf("%s and its drivers hold %s, and no program can use that. It is far more than usual, so one of the drivers probably does not release memory.", system, Bytes(m.Kernel))
	v.Advice = "Restart the computer. If the problem returns after a few days, update the drivers, starting with the network driver."
}

var pageSize = os.Getpagesize()

// waitForPages is the share of time, or more than 1 with several programs, in which
// a program stood still until a page had come from disk.
func waitForPages(m sample.Snapshot) float64 {
	if p := m.Pressure; p != nil {
		wait := p.Memory
		if m.PageIns > paging && m.PageOuts > paging { // otherwise it is somebody who works with files
			wait = max(wait, p.Disk)
		}
		if p.CPU >= 0 {
			// Linux divides by the number of cores that have something to do. One
			// program that stands still all the time counts only a quarter while
			// four cores are busy. With many cores that would make a lot out of nearly
			// nothing.
			wait *= min(max(m.CPU*float64(m.Cores), 1), 4)
		}
		return wait
	}
	if m.DiskDelay >= 0 { // as if every page were a read of its own, so this is the most
		return max(m.PageIns, 0) * m.DiskDelay.Seconds()
	}
	return 1 // unknown, so it does not count against it
}
