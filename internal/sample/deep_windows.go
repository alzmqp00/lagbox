package sample

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// What Windows tells below the task manager. Every question here may stay without
// an answer: on an older Windows, on other hardware, or because a counter is
// damaged. The value is then left at zero, which means unknown.

var (
	installedMemory = kernel32.NewProc("GetPhysicallyInstalledSystemMemory")
	freeSpace       = kernel32.NewProc("GetDiskFreeSpaceExW")
	powerStatus     = kernel32.NewProc("GetSystemPowerStatus")
	devicePower     = kernel32.NewProc("GetDevicePowerState")
	localFree       = kernel32.NewProc("LocalFree")

	powrprof      = syscall.NewLazyDLL(systemFile("powrprof.dll"))
	powerInfo     = powrprof.NewProc("CallNtPowerInformation")
	activeScheme  = powrprof.NewProc("PowerGetActiveScheme")
	overlayScheme = powrprof.NewProc("PowerGetEffectiveOverlayScheme")
	readAC        = powrprof.NewProc("PowerReadACValueIndex")
	readDC        = powrprof.NewProc("PowerReadDCValueIndex")

	gdi32        = syscall.NewLazyDLL(systemFile("gdi32.dll"))
	enumAdapters = gdi32.NewProc("D3DKMTEnumAdapters2")
	openAdapter  = gdi32.NewProc("D3DKMTOpenAdapterFromLuid")
	askAdapter   = gdi32.NewProc("D3DKMTQueryAdapterInfo")
	closeAdapter = gdi32.NewProc("D3DKMTCloseAdapter")
)

const (
	settingsEvery = 10 * time.Second // how often the power settings are read
	diskEvery     = time.Minute      // how often a disk is asked about itself
)

type deepState struct {
	at         time.Duration // of the last look
	cores      []coreTimes
	interrupts float64 // of all cores together, 1.0 is one core
	installed  uint64  // bytes

	settings   powerSettings
	settingsAt time.Duration // 0 before the first look

	disks map[int]*diskState

	adapters []adapter
	seen     map[uint64]bool // graphics adapters that were looked for already
}

func (d *deepState) start() {
	d.cores, d.at = coreUse(), clock()
	var kb uint64
	if installedMemory.Find() == nil {
		if ok, _, _ := installedMemory.Call(uintptr(unsafe.Pointer(&kb))); ok != 0 {
			d.installed = kb << 10
		}
	}
	d.disks = map[int]*diskState{}
	d.seen = map[uint64]bool{}
	d.adapters = listAdapters()
}

// fill adds everything to a snapshot that already has its memory and page numbers.
// busiest is the number of the busiest disk or -1, c is nil while the performance
// counters are loading, and use is what they say about the graphics engines.
func (d *deepState) fill(s *Snapshot, busiest int, disks map[int]diskCounters, c *counters, use map[string]float64) {
	cores, now := coreUse(), clock()
	s.Drivers, d.interrupts = drivers(d.cores, cores, (now - d.at).Seconds()) // the last look may be longer ago than the last snapshot
	d.cores, d.at = cores, now

	s.SwapSize, s.SwapUsed = swap()
	s.Kernel = nonPaged()
	s.Hidden = hidden(d.installed, s.MemTotal)
	s.SystemFree, s.SystemSize = systemDisk()

	var repurposed, sent4, sent6, again4, again6 float64
	if c != nil {
		value := func(name string) float64 { return max(first(c.values(name), 1), 0) }
		repurposed = value("repurposed")
		sent4, sent6 = value("sent4"), value("sent6")
		again4, again6 = value("resent4"), value("resent6")
	}
	s.Thrash = thrash(repurposed, s.PageIns)
	s.Sent = sent4 + sent6
	s.Resent = resent(s.Sent, again4+again6)

	s.Power = d.power(c)
	s.Drive = d.drive(busiest, disks)
	s.Card = d.card(c, use)
}

// coreTimes is SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION, in units of 100 ns.
type coreTimes struct {
	idle, kernel, user, dpc, interrupt int64
	count                              uint32
	_                                  uint32
}

// coreUse asks about every processor. Windows sorts them into groups of up to 64, and
// most of its functions only know the group that the program itself is in.
func coreUse() []coreTimes {
	groups, _, _ := groupCount.Call()
	var all []coreTimes
	for group := range uint16(max(groups, 1)) {
		var cores [64]coreTimes
		var size uint32
		const processorPerformance = 8
		status, _, _ := systemInfoEx.Call(processorPerformance, uintptr(unsafe.Pointer(&group)), unsafe.Sizeof(group), uintptr(unsafe.Pointer(&cores[0])), unsafe.Sizeof(cores), uintptr(unsafe.Pointer(&size)))
		n := int(uintptr(size) / unsafe.Sizeof(cores[0]))
		if status != 0 || n > len(cores) {
			return nil
		}
		all = append(all, cores[:n]...)
	}
	return all
}

// drivers looks at each core alone, because one core that does nothing but serve
// a bad driver makes the mouse stutter, and the mean of all cores would hide it.
func drivers(before, after []coreTimes, seconds float64) (worst, sum float64) {
	if len(before) != len(after) || seconds <= 0 {
		return 0, 0
	}
	for i, now := range after {
		spent := float64(now.dpc-before[i].dpc+now.interrupt-before[i].interrupt) / 1e7 / seconds
		worst = max(worst, spent)
		sum += spent
	}
	return min(worst, 1), sum
}

func swap() (size, used uint64) {
	return pageFiles(askPageFiles(), uint64(syscall.Getpagesize()))
}

func askPageFiles() []byte {
	b := make([]byte, 4096)
	var n uint32
	const pageFileInformation = 18
	status, _, _ := systemInfo.Call(pageFileInformation, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&n)))
	if status != 0 || int(n) > len(b) {
		return nil
	}
	return b[:n]
}

// pageFileNames returns names like \??\C:\pagefile.sys. In each entry a UNICODE_STRING
// follows the numbers, and it points to letters in the same answer.
func pageFileNames() []string {
	b := askPageFiles()
	var out []string
	for at := 0; at+32 <= len(b); {
		length := int(binary.LittleEndian.Uint16(b[at+16:]))
		from := int(binary.LittleEndian.Uint64(b[at+24:]) - uint64(uintptr(unsafe.Pointer(&b[0]))))
		if from >= 0 && from+length <= len(b) {
			letters := make([]uint16, length/2)
			for i := range letters {
				letters[i] = binary.LittleEndian.Uint16(b[from+2*i:])
			}
			out = append(out, syscall.UTF16ToString(letters))
		}
		next := int(binary.LittleEndian.Uint32(b[at:]))
		if next <= 0 {
			break
		}
		at += next
	}
	return out
}

// pageFiles adds up SYSTEM_PAGEFILE_INFORMATION. Each entry starts with the way
// to the next one, its size and the part in use, both in pages.
func pageFiles(b []byte, page uint64) (size, used uint64) {
	for at := 0; at+16 <= len(b); {
		size += uint64(binary.LittleEndian.Uint32(b[at+4:])) * page
		used += uint64(binary.LittleEndian.Uint32(b[at+8:])) * page
		next := int(binary.LittleEndian.Uint32(b[at:]))
		if next <= 0 {
			break
		}
		at += next
	}
	return size, used
}

// nonPaged is the memory of the kernel that can never go to disk: NonPagedPoolPages
// of SYSTEM_PERFORMANCE_INFORMATION.
func nonPaged() uint64 {
	const performanceInformation, at = 2, 116
	var b [1024]byte
	var size uint32
	status, _, _ := systemInfo.Call(performanceInformation, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&size)))
	if status != 0 || size < at+4 {
		return 0
	}
	return uint64(binary.LittleEndian.Uint32(b[at:])) * uint64(syscall.Getpagesize())
}

// hidden leaves out small amounts: every computer keeps some memory for its
// firmware and its graphics chip.
func hidden(installed, usable uint64) uint64 {
	if usable == 0 || installed < usable+512<<20 {
		return 0
	}
	return installed - usable
}

// systemDisk is the drive on which Windows itself is, not always C:.
func systemDisk() (free, size uint64) {
	folder, err := syscall.UTF16PtrFromString(systemFile(""))
	if err != nil || freeSpace.Find() != nil {
		return 0, 0
	}
	var mine, total, all uint64
	if ok, _, _ := freeSpace.Call(uintptr(unsafe.Pointer(folder)), uintptr(unsafe.Pointer(&mine)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&all))); ok == 0 {
		return 0, 0
	}
	return all, total
}

// thrash takes the smaller of the two: pages that are reused while they still held
// something, and pages that had to be read back. Only both together mean that
// memory is thrown out and needed again.
func thrash(repurposed, pageIns float64) float64 {
	return max(min(repurposed, pageIns), 0)
}

func resent(sent, again float64) float64 {
	if sent <= 0 || again <= 0 {
		return 0
	}
	return again / (sent + again)
}

// powerSettings is what the person or the maker of the computer has chosen.
type powerSettings struct {
	maxAC, maxDC uint32 // maximum processor state in percent, plugged in and on battery
	saverPlan    bool   // the classic plan "Power saver"
	efficiency   bool   // the mode "Best power efficiency"
}

func (d *deepState) power(c *counters) *Power {
	var p Power
	if c != nil {
		p.Limit = min(max(first(c.values("limit"), 100), 0), 1)
		p.Heat = hottest(c.values("temperature"))
		p.Hot, p.Starved = throttling(c.values("reasons"), c.values("passive"))
		p.Watts = watts(c.values("watts"))
	}

	if now := clock(); d.settingsAt == 0 || now-d.settingsAt >= settingsEvery {
		d.settings, d.settingsAt = readSettings(), now
	}
	// SYSTEM_POWER_STATUS: line status, battery flag, percent, battery saver, two times.
	var status [12]byte
	known := false
	if powerStatus.Find() == nil {
		ok, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&status[0])))
		known = ok != 0
	}
	p.Battery = known && status[0] == 0
	most := d.settings.maxAC
	if p.Battery {
		most = d.settings.maxDC
	}
	p.Cap = capOf(most)
	p.Saving = saving(known && status[3] == 1, p.Cap > 0 || d.settings.saverPlan, d.settings.efficiency)

	var battery [32]byte // SYSTEM_BATTERY_STATE
	const systemBatteryState = 5
	if powerInfo.Find() == nil {
		if code, _, _ := powerInfo.Call(systemBatteryState, 0, 0, uintptr(unsafe.Pointer(&battery[0])), uintptr(len(battery))); code == 0 {
			p.Draining = draining(battery)
		}
	}
	if p == (Power{}) {
		return nil
	}
	return &p
}

// draining reads AcOnLine, BatteryPresent and Discharging, and the rate in milliwatts
// from SYSTEM_BATTERY_STATE. Some laptops empty a battery slowly on purpose, down to a
// limit that lets it live longer. A charger that is too weak loses much more.
func draining(state [32]byte) bool {
	const unknown, much = math.MinInt32, -5000
	rate := int32(binary.LittleEndian.Uint32(state[16:]))
	return state[0] != 0 && state[1] != 0 && state[3] != 0 && rate != unknown && rate <= much
}

func hottest(kelvin map[string]float64) float64 {
	heat := 0.0
	for _, k := range kelvin {
		if c := k - 273.15; c >= 1 && c <= 125 {
			heat = max(heat, c)
		}
	}
	return heat
}

// throttling reads why thermal zones slow the processor down: 1 is heat, 2 is
// current. passive is the speed that each zone still allows, in percent.
func throttling(reasons, passive map[string]float64) (hot float64, starved bool) {
	for zone, value := range reasons {
		why := uint32(value)
		if why&1 != 0 {
			lost := 0.0
			if left, ok := passive[zone]; ok {
				lost = 1 - left/100
			}
			hot = max(hot, min(max(lost, 0.01), 1))
		}
		starved = starved || why&2 != 0
	}
	return hot, starved
}

// watts adds up the processor packages of the energy meter, which counts in milliwatts.
func watts(meters map[string]float64) float64 {
	sum := 0.0
	for name, milliwatts := range meters {
		if strings.HasSuffix(strings.ToUpper(name), "_PKG") {
			sum += milliwatts / 1000
		}
	}
	return sum
}

func capOf(percent uint32) float64 {
	if percent == 0 || percent >= 100 {
		return 0
	}
	return float64(percent) / 100
}

// saving names the setting that a person would have to change first.
func saving(batterySaver, plan, efficiency bool) string {
	switch {
	case batterySaver:
		return "battery saver"
	case plan:
		return "power plan"
	case efficiency:
		return "efficiency mode"
	}
	return ""
}

var (
	processorSettings = syscall.GUID{Data1: 0x54533251, Data2: 0x82be, Data3: 0x4824, Data4: [8]byte{0x96, 0xc1, 0x47, 0xb6, 0x0b, 0x74, 0x0d, 0x00}}
	maximumState      = syscall.GUID{Data1: 0xbc5038f7, Data2: 0x23e0, Data3: 0x4960, Data4: [8]byte{0x96, 0xda, 0x33, 0xab, 0xaf, 0x59, 0x35, 0xec}}
	powerSaverPlan    = syscall.GUID{Data1: 0xa1841308, Data2: 0x3541, Data3: 0x4fab, Data4: [8]byte{0xbc, 0x81, 0xf7, 0x15, 0x56, 0xf2, 0x0b, 0x4a}}
	efficiencyOverlay = syscall.GUID{Data1: 0x961cc777, Data2: 0x2547, Data3: 0x4f9d, Data4: [8]byte{0x81, 0x74, 0x7d, 0x86, 0x18, 0x1b, 0x8a, 0x7a}}
)

func readSettings() powerSettings {
	var s powerSettings
	if overlayScheme.Find() == nil {
		var overlay syscall.GUID
		if code, _, _ := overlayScheme.Call(uintptr(unsafe.Pointer(&overlay))); code == 0 {
			s.efficiency = overlay == efficiencyOverlay
		}
	}
	if activeScheme.Find() != nil || readAC.Find() != nil || readDC.Find() != nil {
		return s
	}
	var scheme *syscall.GUID
	if code, _, _ := activeScheme.Call(0, uintptr(unsafe.Pointer(&scheme))); code != 0 || scheme == nil {
		return s
	}
	defer localFree.Call(uintptr(unsafe.Pointer(scheme)))
	s.saverPlan = *scheme == powerSaverPlan
	read := func(proc *syscall.LazyProc) uint32 {
		var value uint32
		code, _, _ := proc.Call(0, uintptr(unsafe.Pointer(scheme)), uintptr(unsafe.Pointer(&processorSettings)), uintptr(unsafe.Pointer(&maximumState)), uintptr(unsafe.Pointer(&value)))
		if code != 0 {
			return 0
		}
		return value
	}
	s.maxAC, s.maxDC = read(readAC), read(readDC)
	return s
}

// diskState is what was learned about one disk, and when.
type diskState struct {
	at     time.Duration
	asked  bool // about its moving parts, which do not change
	drive  Drive
	worn   nvmeHeat
	before bool // worn holds the answer of an earlier look
}

func (d *deepState) drive(busiest int, disks map[int]diskCounters) *Drive {
	now := clock()
	for n := range d.disks {
		if _, ok := disks[n]; !ok {
			delete(d.disks, n) // the number may be given to another disk
		}
	}
	for n := range disks {
		state := d.disks[n]
		if state == nil {
			state = &diskState{}
			d.disks[n] = state
		} else if now-state.at < diskEvery {
			continue
		}
		state.at = now
		lookAtDisk(n, state)
	}
	return chooseDrive(d.disks, busiest)
}

// chooseDrive prefers a disk that says it is failing, the worst first, over the
// busiest one.
func chooseDrive(disks map[int]*diskState, busiest int) *Drive {
	chosen, worst := busiest, 0
	rank := map[string]int{"worn out": 1, "failing": 2, "read-only": 3}
	for n, state := range disks {
		if r := rank[state.drive.Failing]; r > worst || r == worst && r > 0 && n < chosen {
			chosen, worst = n, r
		}
	}
	state := disks[chosen]
	if state == nil || state.drive == (Drive{}) {
		return nil
	}
	drive := state.drive
	return &drive
}

// The properties of IOCTL_STORAGE_QUERY_PROPERTY that are asked for here.
const (
	seekPenaltyProperty = 7
	protocolProperty    = 50
	temperatureProperty = 52
	managementProperty  = 56
)

// lookAtDisk asks a disk about itself. Like askDisks it opens it without any right
// to read or write.
func lookAtDisk(n int, state *diskState) {
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, n))
	if err != nil {
		return
	}
	const noAccess = 0
	h, err := syscall.CreateFile(name, noAccess, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	// A hard disk that has stopped turning would start again to answer.
	on := int32(1)
	if ok, _, _ := devicePower.Call(uintptr(h), uintptr(unsafe.Pointer(&on))); ok != 0 && on == 0 {
		return
	}
	query := func(in []byte, size int) []byte {
		out := make([]byte, size)
		var got uint32
		const queryProperty = 0x2D1400
		if syscall.DeviceIoControl(h, queryProperty, &in[0], uint32(len(in)), &out[0], uint32(size), &got, nil) != nil || int(got) > size {
			return nil
		}
		return out[:got]
	}
	property := func(id uint32, size int) []byte {
		var in [12]byte
		binary.LittleEndian.PutUint32(in[:], id)
		return query(in[:], size)
	}

	drive := Drive{Spins: state.drive.Spins}
	if !state.asked {
		if b := property(seekPenaltyProperty, 12); len(b) >= 9 {
			drive.Spins, state.asked = b[8] != 0, true
		}
	}
	drive.Heat, drive.TooHot = temperature(property(temperatureProperty, 512))

	// STORAGE_PROTOCOL_SPECIFIC_DATA asks an NVMe disk for its health log, page 2.
	in := make([]byte, 8+40+512)
	for i, v := range []uint32{protocolProperty, 0, 3 /* NVMe */, 2 /* log page */, 2, 0, 40, 512} {
		binary.LittleEndian.PutUint32(in[4*i:], v)
	}
	log, ok := healthLog(query(in, len(in)))
	var warning byte
	if ok {
		warning = log.warning
		if drive.Heat == 0 {
			drive.Heat = log.heat
		}
		drive.Slowing = state.before && slowedSince(state.worn, log.worn)
		state.worn, state.before = log.worn, true
	}

	var health uint32
	if b := property(managementProperty, 256); len(b) >= 12 {
		health = binary.LittleEndian.Uint32(b[8:])
	}
	drive.Failing = failing(health, warning)
	state.drive = drive
}

// temperature reads STORAGE_TEMPERATURE_DATA_DESCRIPTOR: the temperature of the
// first sensor and the one at which the disk warns. Both in degrees Celsius.
func temperature(b []byte) (heat, tooHot float64) {
	if len(b) < 28 || binary.LittleEndian.Uint16(b[12:]) == 0 {
		return 0, 0
	}
	degrees := func(at int) float64 {
		if v := int16(binary.LittleEndian.Uint16(b[at:])); v > 0 && v <= 150 {
			return float64(v)
		}
		return 0
	}
	tooHot = degrees(10)
	if tooHot == 0 {
		tooHot = degrees(8) // the critical one
	}
	return degrees(26), tooHot
}

// nvmeHeat counts how often and how long a disk has been too warm in its life.
type nvmeHeat struct {
	warningMinutes, criticalMinutes uint32
	count1, count2, time1, time2    uint32 // the two steps in which it slows itself down
}

type nvmeLog struct {
	warning byte
	heat    float64
	worn    nvmeHeat
}

// healthLog takes the answer to the protocol query apart. The data starts where
// the structure after the eight bytes of the header says it does.
func healthLog(b []byte) (nvmeLog, bool) {
	if len(b) < 48 {
		return nvmeLog{}, false
	}
	at := 8 + int(binary.LittleEndian.Uint32(b[24:]))
	if binary.LittleEndian.Uint32(b[28:]) < 512 || at < 48 || at+512 > len(b) {
		return nvmeLog{}, false
	}
	l := b[at : at+512]
	number := func(at int) uint32 { return binary.LittleEndian.Uint32(l[at:]) }
	out := nvmeLog{warning: l[0], worn: nvmeHeat{number(192), number(196), number(216), number(220), number(224), number(228)}}
	if c := float64(binary.LittleEndian.Uint16(l[1:])) - 273; c >= 1 && c <= 150 {
		out.heat = c
	}
	return out, true
}

func slowedSince(before, now nvmeHeat) bool {
	return now.warningMinutes > before.warningMinutes || now.criticalMinutes > before.criticalMinutes ||
		now.count1 > before.count1 || now.count2 > before.count2 || now.time1 > before.time1 || now.time2 > before.time2
}

// failing puts together what Windows says about the health of a disk (1 is
// unhealthy, 2 a warning) and the critical warnings of an NVMe disk.
func failing(health uint32, warning byte) string {
	const spareLow, unreliable, readOnly = 1, 4, 8
	switch {
	case warning&readOnly != 0:
		return "read-only"
	case warning&unreliable != 0 || health == 1 || health == 2:
		return "failing"
	case warning&spareLow != 0:
		return "worn out"
	}
	return ""
}

// adapter is one thing that Windows calls a graphics adapter, also the one that
// only draws in software.
type adapter struct {
	id     uint64 // LUID, high part first as in the names of the counters
	memory uint64 // bytes of its own
	flags  uint32 // D3DKMT_ADAPTERTYPE
	maker  uint32 // number of its maker on the PCI bus
}

const (
	softwareAdapter   = 1 << 2
	integratedAdapter = 1 << 5 // the weaker one of a laptop with two
	largeMemory       = 1 << 30
	hugeMemory        = 5 << 30
	nvidia            = 0x10de
)

type luid struct {
	low  uint32
	high int32
}

// queryAdapter is D3DKMTQueryAdapterInfo for one handle.
func queryAdapter(handle, kind uint32, data unsafe.Pointer, size uintptr) bool {
	q := struct {
		handle, kind uint32
		data         unsafe.Pointer
		size         uint32
	}{handle, kind, data, uint32(size)}
	status, _, _ := askAdapter.Call(uintptr(unsafe.Pointer(&q)))
	return status == 0
}

func closeHandle(handle uint32) { closeAdapter.Call(uintptr(unsafe.Pointer(&handle))) }

func listAdapters() []adapter {
	if enumAdapters.Find() != nil || askAdapter.Find() != nil || closeAdapter.Find() != nil {
		return nil
	}
	type info struct {
		handle  uint32
		id      luid
		sources uint32
		precise uint32
	}
	var list [64]info
	q := struct {
		n    uint32
		list *info
	}{uint32(len(list)), &list[0]}
	if status, _, _ := enumAdapters.Call(uintptr(unsafe.Pointer(&q))); status != 0 || int(q.n) > len(list) {
		return nil
	}
	var out []adapter
	for _, a := range list[:q.n] {
		const segmentSize, adapterType, deviceIDs = 3, 15, 31
		var ids struct{ index, maker, device, subMaker, subSystem, revision, bus uint32 }
		var flags uint32
		var sizes [3]uint64 // dedicated video, dedicated system, shared
		if queryAdapter(a.handle, adapterType, unsafe.Pointer(&flags), unsafe.Sizeof(flags)) &&
			queryAdapter(a.handle, segmentSize, unsafe.Pointer(&sizes), unsafe.Sizeof(sizes)) {
			queryAdapter(a.handle, deviceIDs, unsafe.Pointer(&ids), unsafe.Sizeof(ids))
			out = append(out, adapter{uint64(uint32(a.id.high))<<32 | uint64(a.id.low), sizes[0], flags, ids.maker})
		}
		closeHandle(a.handle)
	}
	return out
}

// pickCard chooses the graphics card with the most memory of its own. A graphics chip
// inside a processor can also claim a few gigabytes, but those are ordinary memory, and
// running out of them slows nothing down. Only cards of Nvidia are never such a chip.
func pickCard(all []adapter) (card adapter, ok bool) {
	for _, a := range all {
		if a.flags&(softwareAdapter|integratedAdapter) == 0 && (a.memory >= hugeMemory || a.maker == nvidia && a.memory >= largeMemory) && a.memory > card.memory {
			card, ok = a, true
		}
	}
	return card, ok
}

// resting tells whether a weaker chip is full while the card does next to nothing.
func resting(card adapter, all []adapter, use map[uint64]float64) bool {
	if use[card.id] >= 0.05 {
		return false
	}
	for _, a := range all {
		weak := a.flags&integratedAdapter != 0 || a.memory < largeMemory
		if a.id != card.id && weak && a.flags&softwareAdapter == 0 && use[a.id] >= 0.9 {
			return true
		}
	}
	return false
}

// cardOf reads the LUID and the rest from a counter name like
// luid_0x00000000_0x0000C85A_phys_0.
func cardOf(name string) (id uint64, rest string, ok bool) {
	_, after, found := strings.Cut(name, "luid_")
	parts := strings.SplitN(after, "_", 3)
	if !found || len(parts) < 2 {
		return 0, "", false
	}
	high, errHigh := strconv.ParseUint(parts[0], 0, 32)
	low, errLow := strconv.ParseUint(parts[1], 0, 32)
	if errHigh != nil || errLow != nil {
		return 0, "", false
	}
	if len(parts) == 3 {
		rest = parts[2]
	}
	return high<<32 | low, rest, true
}

// useByCard is like graphics, but for every adapter alone: the use of its busiest
// engine, all processes together.
func useByCard(use map[string]float64) map[uint64]float64 {
	type engine struct {
		id   uint64
		name string
	}
	engines := map[engine]float64{}
	for name, percent := range use {
		if id, rest, ok := cardOf(name); ok {
			engines[engine{id, rest}] += percent / 100
		}
	}
	out := map[uint64]float64{}
	for e, total := range engines {
		out[e.id] = max(out[e.id], min(total, 1))
	}
	return out
}

// bytesOf adds up one memory counter for one adapter.
func bytesOf(values map[string]float64, card uint64) uint64 {
	sum := 0.0
	for name, v := range values {
		if id, _, ok := cardOf(name); ok && id == card && v > 0 && v < math.MaxInt64 {
			sum += v
		}
	}
	return uint64(sum)
}

// unknownCard marks every adapter that the counters name and tells whether one of
// them is new, so that a card that was plugged in or restarted is found, and one
// that Windows does not list is searched for only once.
func unknownCard(values map[string]float64, listed []adapter, seen map[uint64]bool) bool {
	for _, a := range listed {
		seen[a.id] = true
	}
	unknown := false
	for name := range values {
		if id, _, ok := cardOf(name); ok && !seen[id] {
			seen[id], unknown = true, true
		}
	}
	return unknown
}

func (d *deepState) card(c *counters, use map[string]float64) *Card {
	var dedicated, shared map[string]float64
	if c != nil {
		dedicated, shared = c.values("dedicated"), c.values("shared")
	}
	if unknownCard(shared, d.adapters, d.seen) {
		d.adapters = listAdapters()
	}
	card, ok := pickCard(d.adapters)
	if !ok {
		return nil
	}
	busy := useByCard(use)
	out := &Card{
		Memory:  card.memory,
		Used:    bytesOf(dedicated, card.id),
		Spilled: bytesOf(shared, card.id),
		Resting: use != nil && resting(card, d.adapters, busy),
	}
	// Asking a card that sleeps may wake it up, and one without work is not slowed
	// down by its heat anyway.
	if c != nil && (use == nil || busy[card.id] > 0) {
		out.Heat, out.TooHot = cardHeat(card.id)
	}
	return out
}

// cardHeat reads the temperature of a card and the highest it may have.
func cardHeat(id uint64) (heat, tooHot float64) {
	if openAdapter.Find() != nil {
		return 0, 0
	}
	open := struct {
		id     luid
		handle uint32
	}{id: luid{uint32(id), int32(id >> 32)}}
	if status, _, _ := openAdapter.Call(uintptr(unsafe.Pointer(&open))); status != 0 {
		return 0, 0
	}
	defer closeHandle(open.handle)
	const perfData, perfCaps = 62, 63
	var now adapterPerf
	if queryAdapter(open.handle, perfData, unsafe.Pointer(&now), unsafe.Sizeof(now)) {
		heat = float64(now.temperature) / 10
	}
	var caps adapterCaps
	if queryAdapter(open.handle, perfCaps, unsafe.Pointer(&caps), unsafe.Sizeof(caps)) {
		tooHot = float64(caps.maxTemperature) / 10
	}
	return heat, tooHot
}

// adapterPerf is D3DKMT_ADAPTER_PERFDATA. Temperatures are in tenths of a degree.
type adapterPerf struct {
	index                                           uint32
	memory, maxMemory, maxMemoryOC, bandwidth, pcie uint64
	fan, power, temperature                         uint32
	override                                        uint8
}

// adapterCaps is D3DKMT_ADAPTER_PERFDATACAPS.
type adapterCaps struct {
	index                                uint32
	bandwidth, pcie                      uint64
	fan, maxTemperature, warnTemperature uint32
}
