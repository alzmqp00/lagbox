package diagnose

import (
	"fmt"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// The causes that a task manager does not show.
const (
	Promised   Cause = "promised"        // the system has promised all of its memory, although some of it is free
	Traffic    Cause = "memory-traffic"  // the way between processor and memory is full
	Driver     Cause = "driver"          // a device or its driver keeps interrupting
	Host       Cause = "host"            // this is a virtual machine, and its host is busy
	Failing    Cause = "failing-disk"    // the disk says so itself
	NoRoom     Cause = "full-disk"       // the disk with the system is full
	CardMemory Cause = "graphics-memory" // the graphics card has run out of its own memory
	Ports      Cause = "network-ports"   // nothing new can connect
	Killed     Cause = "memory-kill"     // Linux ended a program to get its memory
	Network    Cause = "network"         // data gets lost on the way
	Blocked    Cause = "blocked"         // a program waits for a disk that does not answer
)

const (
	// Nanoseconds for one fetch from memory. A desktop computer needed 62 to 81 while
	// it calculated, and up to 150 while it rested, because a resting processor is
	// slow on purpose. With two threads that moved data it was 129 and looking things
	// up in a table took 1.5 times as long, with four 188 and 3 times, with eight 232
	// and 5.6 times. Pure calculation hardly noticed any of it.
	usualFetch  = 80.0
	slowFetch   = 220.0 // slow on any computer
	fetchFactor = 2.2   // slow for this one
	leastFetch  = 160.0

	tooHot         = 90.0 // degrees Celsius; most processors for laptops slow down between 90 and 100
	fallenSpeed    = 0.8  // of what it reached shortly before
	lowLimit       = 0.85 // of its nominal speed, guaranteed by the firmware
	fullPromise    = 0.985
	manyInterrupts = 0.5 // of one core
	stolen         = 0.1
	muchStolen     = 0.25
	lostPackets    = 0.05
	fewPackets     = 50    // per second; one bad connection among a few says nothing about the network
	manyPorts      = 0.8   // Docker and virtual machines keep some for themselves, so not all of them can be used
	muchTraffic    = 10000 // packets per second; a remote desktop with moving pictures sent as many
)

// hints are true, but nobody feels them as a lag, or they are not about one moment.
func (v Verdict) hint() bool {
	switch v.Cause {
	case NoReason, OneCore, Stutter, Failing:
		return true
	case Memory, Promised, NoRoom, Scanning, Graphics:
		return v.Mild
	}
	return false
}

func celsius(x float64) string { return fmt.Sprintf("%.0f °C", x) }

func watts(x float64) string { return fmt.Sprintf("%.0f W", x) }

// slowed finds out whether the processor runs slower than it should, and why.
func slowed(m sample.Snapshot, _ string) *Verdict {
	p := sample.Power{}
	if m.Power != nil {
		p = *m.Power
	}
	if m.CPU < 0.4 { // an idle processor slows down on purpose
		return nil
	}
	low := m.Speed > 0 && m.Speed <= lowSpeed
	limited := p.Limit > 0 && p.Limit <= lowLimit && m.Speed <= 0.9
	// Linux adds up the time only when the heat is over, so while it lasts there is
	// just a sign that it began.
	hot := p.Hot >= 0.05 || p.Hot > 0 && p.Heat >= tooHot
	fallen := p.Best > 0 && m.Speed > 0 && m.Speed <= fallenSpeed*p.Best && m.CPU >= busyCPU
	if !low && !limited && !fallen && !hot && !(p.Starved && m.Speed <= 0.9) {
		return nil
	}
	v := &Verdict{Cause: Slowed, Headline: "Your processor has been slowed down.", Weight: weighSlowed + max(lowSpeed-max(m.Speed, 0), 0)}
	switch {
	case low:
		v.Because = fmt.Sprintf("The processor has work to do but runs at %s of its normal speed.", Percent(m.Speed))
	case fallen:
		v.Because = fmt.Sprintf("The processor runs at %s of the speed that it had a few minutes ago.", Percent(m.Speed/p.Best))
	case limited:
		v.Because = fmt.Sprintf("The computer limits the processor to %s of its normal speed.", Percent(p.Limit))
	case m.Speed <= 0:
		v.Because = "The system reports that it slows the processor down because of heat."
	default:
		v.Because = "The processor has to pause repeatedly."
	}
	switch {
	case hot || p.Heat >= tooHot:
		v.Headline = "Your processor is too hot and slows itself down."
		if p.Heat >= tooHot {
			v.Because += fmt.Sprintf(" It is %s hot, and it slows down to protect itself.", celsius(p.Heat))
		} else if m.Speed > 0 {
			v.Because += " It slows down to protect itself from heat."
		}
		v.Advice = "Clear the air vents, place the computer on a hard surface, and remove the dust. If it has a fan that you never hear, have the computer checked."
	case p.Draining:
		v.Headline = "Your charger appears to supply too little power for the current workload."
		v.Because += " The computer is plugged in, but the battery is still draining."
		v.Advice = "Use the charger that came with the computer, plugged directly into a wall socket."
	case fallen && m.Speed >= 1 && !limited && !p.Starved && !p.Battery && p.Saving == "" && p.Watts == 0:
		// It is still faster than its makers promise. Most computers do that only for a while.
		v.Because += " A computer does this to protect itself from heat or to save its battery."
		v.Advice = "Try a faster power mode or better cooling, which can raise the limit. This is normal for many laptops: they reach full speed only for the first half minute."
	case p.Starved:
		v.Because += " The power supply cannot deliver enough current."
		v.Advice = "Use the charger that came with the computer. If you already do, have the charger checked."
	case p.Saving != "":
		v.Headline = "A power-saving setting is limiting your processor."
		v.Because += map[string]string{
			"battery saver":   " The battery saver is on.",
			"efficiency mode": " The power mode is set to efficiency.",
			"power plan":      " The power plan does not allow a higher speed.",
		}[p.Saving]
		v.Advice = "Choose a faster power mode in Settings when you need more speed."
	case p.Battery:
		v.Because += " The computer is running on battery, and many computers save energy then."
		v.Advice = "Plug it in."
	case p.Watts > 0 && (fallen || p.MaxWatts > 0 && p.Watts >= 0.9*p.MaxWatts):
		v.Headline = "Your processor has reached its power limit."
		v.Because += fmt.Sprintf(" Its power is limited to about %s.", watts(p.Watts))
		v.Advice = "Try a faster power mode or better cooling, which can raise the limit. This is normal for many laptops: they reach full speed only for the first half minute."
		if !low {
			v.Mild, v.Weight = true, weighPowerLimit
		}
	case limited:
		v.Because += " The computer does not report whether heat or a lack of power is the reason."
		v.Advice = "Plug the computer in, clear the air vents, and make sure that no power-saving mode is on."
	default:
		v.Because += " A computer does this to protect itself from heat or to save its battery."
		v.Advice = "Plug the computer in, clear the air vents, and make sure that no power-saving mode is on."
	}
	if fallen && m.Speed >= 1 && !hot && !p.Draining && !p.Starved && !v.Mild {
		v.Mild, v.Weight = true, weighNoTurbo
	}
	if m.Speed > 0 {
		v.Facts = append(v.Facts, Fact{"processor speed", Percent(m.Speed), "100% or more"})
	}
	v.Facts = append(v.Facts, Fact{"processor load", Percent(m.CPU), "under 85%"})
	if p.Heat >= 80 {
		v.Facts = append(v.Facts, Fact{"processor temperature", celsius(p.Heat), "under 90 °C"})
	}
	if p.Watts > 0 {
		v.Facts = append(v.Facts, Fact{"processor power", watts(p.Watts), ""})
	}
	if p.MaxWatts > 0 {
		v.Facts = append(v.Facts, Fact{"long-term power limit", watts(p.MaxWatts), ""})
	}
	return v
}

// promised is about virtual memory. Windows promises memory to programs before they
// use it, and it can promise only as much as memory and page file hold together. When
// that is gone, programs fail although memory is free.
func promised(m sample.Snapshot, system string) *Verdict {
	if m.CommitLimit == 0 || m.Commit <= fullCommit || m.MemTotal == 0 || float64(m.MemFree) < 1.5*fullMemory*float64(m.MemTotal) {
		return nil // without free memory, the rule for memory says what matters
	}
	used := uint64(m.Commit * float64(m.CommitLimit))
	v := &Verdict{
		Cause:    Promised,
		Mild:     m.Commit < fullPromise,
		Headline: "Your virtual memory is almost full.",
		Because:  fmt.Sprintf("Programs have reserved %s of the %s that %s can provide. %s of physical memory is still free, so nothing is slow yet.", Bytes(used), Bytes(m.CommitLimit), system, Bytes(m.MemFree)),
		Weight:   weighMuchPromised,
		Facts: []Fact{
			{"committed memory", fmt.Sprintf("%s of %s", Bytes(used), Bytes(m.CommitLimit)), "under 90%"},
			{"memory free", fmt.Sprintf("%s of %s", Bytes(m.MemFree), Bytes(m.MemTotal)), "over 10%"},
		},
	}
	if !v.Mild {
		v.Headline, v.Weight = "Your virtual memory is full.", weighPromised
		v.Because = fmt.Sprintf("Programs have reserved %s of the %s that %s can provide. They can crash as soon as they need more, although %s of physical memory is free.", Bytes(used), Bytes(m.CommitLimit), system, Bytes(m.MemFree))
	}
	v.Advice = "Close a few programs, or let Windows manage the size of the page file."
	if top := most(m.Programs, func(p sample.Program) float64 { return float64(p.Reserved) }); top != nil {
		if float64(top.Reserved) >= 0.2*float64(m.CommitLimit) {
			v.Culprit = top.Name
			v.Advice = giveBack(top, top.Reserved, system)
		}
		v.Facts = append(v.Facts, Fact{top.Name, "reserved " + Bytes(top.Reserved), ""})
	}
	return v
}

// traffic is the reason that is hardest to find by hand: the processor looks half idle
// and memory is free, but everything that needs data has to wait for it.
func traffic(m sample.Snapshot, _ string) *Verdict {
	usual := m.UsualFetch
	if m.Fetch == 0 || m.CPU >= 0 && m.CPU < 0.15 {
		return nil
	}
	if usual == 0 && m.Fetch < slowFetch || usual > 0 && (m.Fetch < fetchFactor*usual || m.Fetch < leastFetch) {
		return nil
	}
	compared := "as on most computers"
	if usual > 0 {
		compared = "as usual"
	} else {
		usual = usualFetch
	}
	factor := m.Fetch / usual
	v := &Verdict{
		Cause:    Traffic,
		Mild:     factor < 2.75,
		Headline: "Memory cannot keep up with your programs.",
		Because:  fmt.Sprintf("Fetching data from memory takes about %s as long %s. Programs that move large amounts of data compete for access to memory and for the processor cache.", times(factor), compared),
		Advice:   "Pause one of the programs that are processing large amounts of data.",
		Weight:   weighTraffic,
		Facts:    []Fact{{"memory response time", fmt.Sprintf("%.0f ns", m.Fetch), fmt.Sprintf("about %.0f ns", usual)}},
	}
	if v.Mild {
		v.Weight = weighMildTraffic
	}
	busy, words := load(m)
	v.Facts = append(v.Facts, Fact{"processor load", words, "under 85%"})
	top := most(m.Programs, func(p sample.Program) float64 { return p.CPU })
	if top != nil && top.CPU > mostOfIt*busy*float64(m.Cores) {
		v.Culprit = top.Name
		v.Because += fmt.Sprintf(" The probable source is %s, which is using the processor the most.", top.Name)
		v.Advice = closeIt(top.Name, fmt.Sprintf("Let %s finish, or pause it.", top.Name))
		v.Facts = append(v.Facts, Fact{top.Name, fmt.Sprintf("%.1f of %d cores", top.CPU, m.Cores), ""})
	}
	return v
}

func drivers(m sample.Snapshot, _ string) *Verdict {
	if m.Drivers < manyInterrupts || m.Sent >= muchTraffic { // that takes interrupts, and no device is broken
		return nil
	}
	return &Verdict{
		Cause:    Driver,
		Headline: "A device keeps interrupting your processor.",
		Because:  fmt.Sprintf("One core spends %s of its time on signals from devices. Sound can crackle and the mouse can stutter. No program is the cause.", Percent(m.Drivers)),
		Advice:   "Eject USB disks before you unplug them, then unplug USB devices one at a time to find the cause. Also update the network, sound and graphics drivers.",
		Weight:   weighDriver,
		Facts:    []Fact{{"interrupts on one core", Percent(m.Drivers), "under 10%"}},
	}
}

func host(m sample.Snapshot, _ string) *Verdict {
	if m.Stolen < stolen {
		return nil
	}
	v := &Verdict{
		Cause:    Host,
		Headline: "The server that this virtual machine runs on is busy.",
		Because:  fmt.Sprintf("It gave %s of your processor time to others.", Percent(m.Stolen)),
		Advice:   "Move to another host, or contact the person who manages it. This cannot be fixed from inside the virtual machine.",
		Weight:   weighHost + m.Stolen,
		Facts:    []Fact{{"time given to others", Percent(m.Stolen), "under 5%"}},
	}
	if m.Stolen < muchStolen && m.CPU < busyCPU { // whoever waits for the disk does not miss it
		v.Mild, v.Weight = true, weighMildHost
	}
	return v
}

func failing(m sample.Snapshot, _ string) *Verdict {
	if m.Drive == nil || m.Drive.Failing == "" {
		return nil
	}
	v := &Verdict{
		Cause:    Failing,
		Headline: "Your disk reports that it is failing.",
		Because:  "The self-monitoring of the disk reports a problem.",
		Advice:   "Back up your important files to another disk today. Then replace this disk.",
		Weight:   weighFailing,
		Facts:    []Fact{{"disk self-check", m.Drive.Failing, "healthy"}},
	}
	switch m.Drive.Failing {
	case "read-only":
		v.Because = "It no longer accepts new data, to protect what is stored on it."
	case "worn out":
		v.Because = "Its spare capacity is nearly used up."
	}
	return v
}

func noRoom(m sample.Snapshot, _ string) *Verdict {
	const gb = 1 << 30
	share := float64(m.SystemFree) / float64(max(m.SystemSize, 1))
	if m.SystemSize == 0 || m.SystemFree >= 10*gb || share >= 0.05 {
		return nil
	}
	v := &Verdict{
		Cause:    NoRoom,
		Mild:     true,
		Headline: "Your disk is nearly full, but nothing is slow yet.",
		Because:  "A disk needs free space to stay fast, and the system needs it for updates and as extra memory.",
		Advice:   "Empty the trash and move large files to another location.",
		Weight:   weighLittleRoom,
		Facts:    []Fact{{"disk free", fmt.Sprintf("%s of %s", Bytes(m.SystemFree), Bytes(m.SystemSize)), "over 10%"}},
	}
	if m.FullDisk != "" {
		v.Facts = append(v.Facts, Fact{"this disk", m.FullDisk, ""})
	}
	if m.SystemFree < gb/2 {
		v.Mild, v.Weight = false, weighNoRoom
		v.Headline = "Your disk is full."
		v.Because = "Programs cannot save anything, and the system cannot use the disk as extra memory."
	}
	return v
}

// cardMemory looks at graphics cards with memory of their own. A game likes to fill all
// of it, so that alone proves nothing. It is slow once things have to stay outside.
func cardMemory(m sample.Snapshot, _ string) *Verdict {
	c := m.Card
	if c == nil || c.Memory == 0 || float64(c.Used) < 0.93*float64(c.Memory) || c.Spilled < 512<<20 {
		return nil
	}
	v := &Verdict{
		Cause:    CardMemory,
		Headline: "The memory of your graphics card is full.",
		Because:  fmt.Sprintf("%s did not fit any more and had to go into the memory of the computer, which the card reaches many times slower.", Bytes(c.Spilled)),
		Advice:   "Choose smaller textures or a lower resolution in a game. Otherwise close what uses the graphics card.",
		Weight:   weighCardSpace,
		Facts: []Fact{
			{"graphics memory used", fmt.Sprintf("%s of %s", Bytes(c.Used), Bytes(c.Memory)), "under 90%"},
			{"did not fit", Bytes(c.Spilled), "near 0"},
		},
	}
	if top := most(m.Programs, func(p sample.Program) float64 { return p.GPU }); top != nil && top.GPU > mostOfIt*m.GPU {
		v.Culprit = top.Name
	}
	return v
}

func killed(m sample.Snapshot, _ string) *Verdict {
	if m.Killed == 0 {
		return nil
	}
	return &Verdict{
		Cause:    Killed,
		Headline: "Linux ended a program because no memory was left.",
		Because:  "It chose the one that gave back the most memory. What had not been saved was lost.",
		Advice:   "The command journalctl -k names the program. Give the computer more memory, or run fewer programs at once.",
		Weight:   weighKilled,
		Facts:    []Fact{{"memory free", fmt.Sprintf("%s of %s", Bytes(m.MemFree), Bytes(m.MemTotal)), "over 10%"}},
	}
}

func ports(m sample.Snapshot, _ string) *Verdict {
	if m.Ports < manyPorts {
		return nil
	}
	v := &Verdict{
		Cause:    Ports,
		Headline: "Your computer is running out of network ports.",
		Because:  fmt.Sprintf("%.0f of the %d ports for new connections are in use. When none is left, web pages and programs cannot connect.", m.Ports*sample.AllPorts, sample.AllPorts),
		Advice:   "Restart the computer if nothing can connect any more.",
		Weight:   weighPorts,
		Facts:    []Fact{{"network ports in use", Percent(m.Ports), "under 50%"}},
	}
	top := most(m.Programs, func(p sample.Program) float64 { return float64(p.Ports) })
	if top != nil && float64(top.Ports) > mostOfIt*m.Ports*sample.AllPorts {
		v.Culprit = top.Name
		v.Because += fmt.Sprintf(" Most of them belong to %s.", top.Name)
		v.Advice = closeIt(top.Name, fmt.Sprintf("If you are waiting for %s, let it finish. Otherwise, close it.", top.Name))
		v.Facts = append(v.Facts, Fact{top.Name, fmt.Sprintf("%d ports", top.Ports), ""})
	}
	return v
}

func network(m sample.Snapshot, _ string) *Verdict {
	if m.Sent < fewPackets || m.Resent < lostPackets {
		return nil
	}
	return &Verdict{
		Cause:    Network,
		Headline: "Your network is losing data.",
		Because:  fmt.Sprintf("%.0f of 100 packets had to be sent again, so web pages and videos can be slow although this computer itself is fine.", 100*m.Resent),
		Advice:   "Move closer to the router or use a network cable. If that does not help, restart the router.",
		Weight:   weighNetwork,
		Facts:    []Fact{{"data sent again", Percent(m.Resent), "under 1%"}},
	}
}

func blocked(m sample.Snapshot, _ string) *Verdict {
	if len(m.Blocked) == 0 || m.DiskBusy >= busyDisk { // behind a slow disk everybody waits a while
		return nil
	}
	name := m.Blocked[0]
	return &Verdict{
		Cause:    Blocked,
		Culprit:  name,
		Headline: fmt.Sprintf("%s is waiting for a disk that does not respond.", name),
		Because:  "It has made no progress and cannot even be closed. This happens with network drives that are disconnected and with disks that are failing.",
		Advice:   "Check first whether network drives and USB disks are still connected.",
		Weight:   weighBlocked,
		Facts:    []Fact{{name, "no progress", ""}},
	}
}

// whyTheDisk adds what the disk is and how it feels, because that explains a lot.
func whyTheDisk(v *Verdict, m sample.Snapshot) {
	if d := m.Drive; d != nil {
		hot := d.Slowing || d.TooHot > 0 && d.Heat >= d.TooHot
		if hot {
			v.Headline = "Your disk is too hot and slows itself down."
			v.Advice = "Improve the airflow around the disk. Many fast SSDs need a heat sink."
		}
		if d.Heat > 0 && (hot || d.TooHot > 0 && d.Heat >= d.TooHot-10) {
			v.Facts = append(v.Facts, Fact{"disk temperature", celsius(d.Heat), "under " + celsius(d.TooHot)})
		}
		if d.Spins && !v.Mild {
			v.Because += " It is a hard disk with moving parts, which manages only about a hundred requests per second."
		}
	}
	// Large writes that become far slower while everything else stays the same: small
	// writes would be slow for another reason, so their size counts too.
	if m.BestWrite >= 200e6 && m.DiskWrite > 0 && m.DiskWrite <= 0.35*m.BestWrite && m.WriteSize >= 64<<10 {
		if m.Drive == nil || !m.Drive.Spins {
			v.Because += fmt.Sprintf(" It was %.0f times as fast before. That is typical of an SSD whose fast part is full.", m.BestWrite/m.DiskWrite)
		}
		v.Facts = append(v.Facts, Fact{"writes per second", Bytes(uint64(m.DiskWrite)), Bytes(uint64(m.BestWrite)) + " before"})
	}
	if m.Unwritten >= 512<<20 {
		v.Facts = append(v.Facts, Fact{"still to be written", Bytes(m.Unwritten), "near 0"})
	}
}

// Remember looks at what was recorded before, to know what is usual on this computer.
func Remember(past []sample.Snapshot, now []sample.Snapshot) {
	var u sample.Usual
	for _, s := range past {
		u.Learn(s)
	}
	for i := range now {
		u.Learn(now[i])
		u.Fill(&now[i])
	}
}
