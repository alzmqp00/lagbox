package sample

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// deepReader fills in what lies deeper. Everything it reads is below root, which
// is "/" outside of tests. Any file may be missing, and then only its value stays
// unknown.
type deepReader struct {
	root string

	// found once, because searching /sys takes longer than reading it
	throttles []string // thermal_throttle folders
	sensors   []string // temperature files of the processor
	zones     []zone
	policies  []string // cpufreq folders
	drives    map[string]driveFiles

	stolen    cpuShare
	cores     map[string]cpuShare
	refaults  int64
	sent      tcpCounts
	throttled map[string]uint64
	energy    map[string]uint64

	// settings change rarely
	settled  time.Time
	settings Power
	drive    Drive
	driveOf  string
	driveAt  time.Time

	before, now map[int]task
	blocked     []string
	reading     int // counts the readings of the process table
}

const settle = 10 * time.Second

type zone struct {
	dir     string
	wraps   uint64 // energy_uj starts again from zero after this
	counted bool   // the mmio zones are a second view of the same package
}

type driveFiles struct {
	spins      bool
	heat, warn string
}

// task is what has to stay the same for a program to count as standing still.
type task struct {
	times
	faults uint64
	stuck  bool
	thread int  // a thread that waited for a disk when the threads were last looked at
	held   bool // the same one as the time before, with nothing done in between
}

func newDeep(root string) *deepReader {
	d := &deepReader{root: root, refaults: -1, drives: map[string]driveFiles{}, now: map[int]task{}}
	d.throttles = d.glob("sys/devices/system/cpu/cpu[0-9]*/thermal_throttle")
	d.sensors = d.cpuSensors()
	d.policies = d.glob("sys/devices/system/cpu/cpufreq/policy[0-9]*")
	for _, dir := range append(d.glob("sys/class/powercap/intel-rapl:*"), d.glob("sys/class/powercap/intel-rapl-mmio:*")...) {
		if strings.HasPrefix(word(dir+"/name"), "package") {
			wraps := number(word(dir + "/max_energy_range_uj"))
			d.zones = append(d.zones, zone{dir, wraps, !strings.Contains(filepath.Base(dir), "mmio")})
		}
	}
	return d
}

func (d *deepReader) path(name string) string   { return filepath.Join(d.root, name) }
func (d *deepReader) glob(name string) []string { m, _ := filepath.Glob(d.path(name)); return m }

// word is the content of a small file, or "" when it cannot be read.
func word(path string) string {
	text, _ := read(path)
	return strings.TrimSpace(text)
}

// read takes what Read has at hand and fills in the rest. elapsed is 0 for the
// first reading, disk is the busiest one or "".
func (d *deepReader) read(out *Deep, now time.Time, elapsed float64, stat, meminfo, vmstat, disk string, busy float64) {
	total, cores := parseShares(stat)
	out.Stolen = share(d.stolen, total, elapsed)
	for name, core := range cores {
		// A few ticks are too little to say what share a core spends on anything.
		if old := d.cores[name]; core.total >= old.total+ticksPerSecond/2 {
			out.Drivers = max(out.Drivers, share(old, core, elapsed))
		}
	}
	d.stolen, d.cores = total, cores

	refaults := parseRefaults(vmstat)
	if d.refaults >= 0 && refaults >= d.refaults && elapsed > 0 {
		out.Thrash = float64(refaults-d.refaults) / elapsed
	}
	d.refaults = refaults

	out.SwapSize, out.SwapUsed, out.Kernel, out.Unwritten = parseMemory(meminfo)

	text, _ := read(d.path("proc/net/snmp"))
	sent := parseTCP(text)
	out.Sent, out.Resent = resent(d.sent, sent, elapsed)
	d.sent = sent

	// Programs fail as well when one of these is full, and on a server they are often separate.
	for _, place := range []string{"", "var", "home", "tmp"} {
		free, size := space(d.path(place))
		if size > 0 && (place == "" || float64(free)/float64(size) < min(0.05, float64(out.SystemFree)/float64(max(out.SystemSize, 1)))) {
			if out.SystemFree, out.SystemSize, out.FullDisk = free, size, ""; place != "" {
				out.FullDisk = "/" + place
			}
		}
	}

	out.Power = d.power(now, elapsed)
	out.Drive = d.disk(now, disk, busy)
}

// ------------------------------------------------------------------ processor

func (d *deepReader) power(now time.Time, elapsed float64) *Power {
	if d.settled.IsZero() || now.Sub(d.settled) >= settle {
		d.settings, d.settled = d.readSettings(), now
	}
	p := d.settings
	p.Hot = d.hot(elapsed)
	p.Heat = d.heat()
	p.Watts = d.watts(elapsed)
	if p == (Power{}) {
		return nil
	}
	return &p
}

// hot reads the counters of Intel processors. The time is only added when the
// processor stops slowing down, so a count that grew says something too.
func (d *deepReader) hot(elapsed float64) float64 {
	now := map[string]uint64{}
	var longest uint64
	again := false
	for _, dir := range d.throttles {
		for _, kind := range []string{"/core_throttle_", "/package_throttle_"} {
			for _, what := range []string{"total_time_ms", "count"} {
				file := dir + kind + what
				text := word(file)
				if text == "" {
					continue
				}
				n := number(text)
				now[file] = n
				if old, ok := d.throttled[file]; ok && n > old {
					if what == "count" {
						again = true
					} else {
						longest = max(longest, n-old)
					}
				}
			}
		}
	}
	d.throttled = now
	if elapsed <= 0 {
		return 0
	}
	hot := min(float64(longest)/1000/elapsed, 1)
	if again {
		hot = max(hot, 0.01)
	}
	return hot
}

func (d *deepReader) cpuSensors() []string {
	var out []string
	for _, dir := range d.glob("sys/class/hwmon/hwmon[0-9]*") {
		switch word(dir + "/name") {
		case "coretemp", "k10temp", "zenpower", "cpu_thermal":
		default:
			continue
		}
		inputs, _ := filepath.Glob(dir + "/temp*_input")
		// Some AMD processors add an offset to Tctl to steer their fans, and
		// then give the real temperature as Tdie.
		label := func(input string) string { return word(strings.TrimSuffix(input, "input") + "label") }
		offset := slices.ContainsFunc(inputs, func(f string) bool { return label(f) == "Tdie" })
		for _, input := range inputs {
			if !offset || label(input) != "Tctl" {
				out = append(out, input)
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, dir := range d.glob("sys/class/thermal/thermal_zone[0-9]*") {
		if kind := word(dir + "/type"); kind == "x86_pkg_temp" || kind == "cpu-thermal" {
			out = append(out, dir+"/temp")
		}
	}
	return out
}

func (d *deepReader) heat() float64 {
	hottest := 0.0
	for _, file := range d.sensors {
		hottest = max(hottest, degrees(word(file)))
	}
	return hottest
}

// degrees reads thousandths of a degree. Broken sensors give values that no
// working processor or disk has, and then it returns 0.
func degrees(text string) float64 {
	c := float64(number(text)) / 1000
	if c < 1 || c > 125 {
		return 0
	}
	return c
}

// watts is what the hungriest package used. Usually only root may read this.
func (d *deepReader) watts(elapsed float64) float64 {
	now := map[string]uint64{}
	most := 0.0
	for _, z := range d.zones {
		if !z.counted {
			continue
		}
		text := word(z.dir + "/energy_uj")
		if text == "" {
			continue
		}
		n := number(text)
		now[z.dir] = n
		if old, ok := d.energy[z.dir]; ok {
			if w := power(old, n, z.wraps, elapsed); w <= 1000 {
				most = max(most, w)
			}
		}
	}
	d.energy = now
	return most
}

// power turns two readings of an energy counter in microjoules into watts.
func power(before, after, wraps uint64, elapsed float64) float64 {
	if elapsed <= 0 {
		return 0
	}
	if after < before {
		if wraps < before {
			return 0
		}
		after += wraps
	}
	return float64(after-before) / 1e6 / elapsed
}

func (d *deepReader) maxWatts() float64 {
	least := 0.0
	for _, z := range d.zones {
		if on := word(z.dir + "/enabled"); on != "" && on != "1" {
			continue
		}
		for i := range 5 {
			prefix := z.dir + "/constraint_" + strconv.Itoa(i)
			if word(prefix+"_name") != "long_term" {
				continue
			}
			w := float64(number(word(prefix+"_power_limit_uw"))) / 1e6
			if w >= 1 && w <= 1000 && (least == 0 || w < least) {
				least = w
			}
		}
	}
	return least
}

type policy struct {
	driver, governor string
	allowed, highest uint64 // kHz
}

func (d *deepReader) readSettings() Power {
	var policies []policy
	for _, dir := range d.policies {
		policies = append(policies, policy{
			driver:   word(dir + "/scaling_driver"),
			governor: word(dir + "/scaling_governor"),
			allowed:  number(word(dir + "/scaling_max_freq")),
			highest:  number(word(dir + "/cpuinfo_max_freq")),
		})
	}
	const cpu = "sys/devices/system/cpu/"
	p := Power{
		MaxWatts: d.maxWatts(),
		Saving: saving(word(d.path("sys/firmware/acpi/platform_profile")),
			word(d.path(cpu+"intel_pstate/no_turbo")), word(d.path(cpu+"cpufreq/boost")), policies),
	}
	p.Limit, p.Cap = limits(policies, number(word(d.path(cpu+"intel_pstate/max_perf_pct"))), p.Saving != "")

	var supplies []supply
	for _, dir := range d.glob("sys/class/power_supply/*") {
		supplies = append(supplies, supply{
			kind:   word(dir + "/type"),
			online: word(dir + "/online"),
			status: word(dir + "/status"),
			scope:  word(dir + "/scope"),
			watts:  drain(word(dir+"/power_now"), word(dir+"/current_now"), word(dir+"/voltage_now")),
		})
	}
	p.Battery, p.Draining = battery(supplies)
	return p
}

// limits returns the part of its speed that the processor is allowed to use, and
// the part of that which is known to be a setting. Both are 0 without a limit.
func limits(policies []policy, percent uint64, saves bool) (limit, plan float64) {
	highest := 0.0
	for _, p := range policies {
		if p.allowed > 0 && p.highest > 0 {
			highest = max(highest, float64(p.allowed)/float64(p.highest))
		}
	}
	if highest > 0 && highest < 1 {
		limit = highest
		if saves {
			plan = highest
		}
	}
	if percent > 0 && percent < 100 {
		share := float64(percent) / 100
		if limit == 0 || share < limit {
			limit = share
		}
		if plan == 0 || share < plan {
			plan = share
		}
	}
	return limit, plan
}

// saving names the setting that saves energy, if there is one.
func saving(profile, noTurbo, boost string, policies []policy) string {
	if profile == "low-power" || profile == "quiet" {
		return "efficiency mode"
	}
	if noTurbo == "1" || boost == "0" {
		return "power plan"
	}
	for _, p := range policies {
		// For these two drivers "powersave" is the normal setting, which still
		// runs as fast as needed.
		if p.governor == "powersave" && p.driver != "" && p.driver != "intel_pstate" && p.driver != "amd-pstate-epp" {
			return "power plan"
		}
	}
	return ""
}

type supply struct {
	kind, online, status, scope string
	watts                       float64 // that flow in or out; 0 is unknown
}

// drain reads the power of a battery. Some tell it in microwatts, others only the current
// and the voltage in microamperes and microvolts.
func drain(power, current, voltage string) float64 {
	if p := number(strings.TrimPrefix(power, "-")); p > 0 {
		return float64(p) / 1e6
	}
	return float64(number(strings.TrimPrefix(current, "-"))) / 1e6 * float64(number(voltage)) / 1e6
}

// battery tells whether the computer runs on its battery, and whether the
// battery gets emptier although it is plugged in. Mice and headphones have
// batteries too, with the scope "Device". Some computers let their battery rest at 80 % and
// lose a little meanwhile, so a trickle means nothing.
func battery(supplies []supply) (on, draining bool) {
	const trickle = 5 // watts
	discharging, much, mains, plugged, usb := false, false, false, false, false
	for _, s := range supplies {
		switch {
		case s.scope == "Device" || s.kind == "":
		case s.kind == "Battery":
			discharging = discharging || s.status == "Discharging"
			much = much || s.status == "Discharging" && s.watts >= trickle
		case s.kind == "Mains":
			mains = true
			plugged = plugged || s.online != "" && s.online != "0"
		case strings.HasPrefix(s.kind, "USB"):
			usb = usb || s.online != "" && s.online != "0"
		}
	}
	// USB ports can also give power away, so they only count without a socket.
	if !mains {
		plugged = usb
	}
	return discharging && !plugged, much && plugged
}

// ------------------------------------------------------------------ disk

func (d *deepReader) disk(now time.Time, name string, busy float64) *Drive {
	if name == "" {
		return nil
	}
	if name != d.driveOf || now.Sub(d.driveAt) >= settle {
		files, ok := d.drives[name]
		if !ok {
			files = d.findDrive(name)
			d.drives[name] = files
		}
		d.drive, d.driveOf, d.driveAt = Drive{Spins: files.spins}, name, now
		// Asking a resting hard disk for its temperature can keep it awake.
		if files.heat != "" && (!files.spins || busy > 0) {
			d.drive.Heat = degrees(word(files.heat))
			if warn := degrees(word(files.warn)); warn >= 30 {
				d.drive.TooHot = warn
			}
		}
	}
	if d.drive == (Drive{}) {
		return nil
	}
	out := d.drive
	return &out
}

func (d *deepReader) findDrive(name string) driveFiles {
	block := d.path("sys/block/" + name)
	f := driveFiles{spins: spins(name, word(block+"/queue/rotational"), word(block+"/removable"),
		word(block+"/device/vendor"), word(block+"/device/model"))}
	// Where the sensor hangs depends on the driver and the age of the kernel.
	for _, pattern := range []string{"hwmon*", "hwmon/hwmon*", "nvme*/hwmon*", "device/hwmon/hwmon*"} {
		dirs, _ := filepath.Glob(block + "/device/" + pattern)
		for _, dir := range dirs {
			kind := word(dir + "/name")
			// A PCI device may carry sensors of other things.
			if kind != "nvme" && kind != "drivetemp" {
				continue
			}
			if _, err := os.Stat(dir + "/temp1_input"); err == nil {
				f.heat, f.warn = dir+"/temp1_input", dir+"/temp1_max"
				return f
			}
		}
	}
	return f
}

// spins believes the kernel about moving parts, except for disks that only exist
// in software and for USB sticks, which often claim to rotate.
func spins(name, rotational, removable, vendor, model string) bool {
	if rotational != "1" || removable == "1" || strings.HasPrefix(name, "vd") || strings.HasPrefix(name, "xvd") {
		return false
	}
	for _, virtual := range []string{"QEMU", "VMware", "Msft", "Virtual", "VBOX"} {
		if strings.Contains(vendor, virtual) || strings.Contains(model, virtual) {
			return false
		}
	}
	return true
}

// ------------------------------------------------------------------ programs

// process takes one program of this reading and returns how many pages per
// second it had to wait for.
func (d *deepReader) process(pid int, stat string, t times, elapsed float64) float64 {
	state, faults := parseState(stat)
	n := task{times: t, faults: faults, stuck: state == 'D'}
	old, ok := d.before[pid]
	// The number of a finished process is used again, so compare the start time too.
	if !ok || old.started != t.started || elapsed <= 0 {
		d.now[pid] = n
		return 0
	}
	// A program that only uses a slow disk is often in state D too, but gets on
	// between two readings. Very short intervals cannot tell the two apart.
	still := old.times == n.times && old.faults == n.faults
	if still {
		// The state above is only that of the first thread. Reading all of them
		// costs more, so only those of programs that did nothing, every second time.
		n.thread, n.held = old.thread, old.held
		if d.reading%2 == 1 && !n.stuck && threads(stat) > 1 {
			n.thread = d.waiting(pid, old.thread)
			n.held = n.thread != 0 && n.thread == old.thread && elapsed >= 1
		}
	}
	d.now[pid] = n
	if still && (old.stuck && n.stuck && elapsed >= 1 || n.held) {
		name, _ := parseProcess(pid, stat)
		d.blocked = append(d.blocked, display(name.name))
	}
	if faults < old.faults {
		return 0
	}
	return float64(faults-old.faults) / elapsed
}

// waiting returns a thread that waits for a disk, the given one if it still does,
// or 0.
func (d *deepReader) waiting(pid, same int) int {
	dir := d.path("proc/" + strconv.Itoa(pid) + "/task")
	found := 0
	for _, name := range names(dir) {
		tid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		text, err := read(dir + "/" + name + "/stat")
		if err != nil {
			continue
		}
		if state, _ := parseState(text); state == 'D' {
			if tid == same {
				return tid
			}
			found = tid
		}
	}
	return found
}

// turn ends a reading of the process table and returns the programs that stood
// still.
func (d *deepReader) turn() []string {
	d.before, d.now = d.now, map[int]task{}
	d.reading++
	out := d.blocked
	d.blocked = nil
	slices.Sort(out)
	return slices.Compact(out)
}

// ------------------------------------------------------------------ parsing

// parseState reads the state and the number of major page faults from
// /proc/<pid>/stat.
func parseState(text string) (state byte, faults uint64) {
	f := strings.Fields(text[strings.LastIndexByte(text, ')')+1:]) // f[0] is the third field
	if len(f) < 10 {
		return 0, 0
	}
	return f[0][0], number(f[9])
}

// threads reads the number of threads from /proc/<pid>/stat, or 0.
func threads(text string) uint64 {
	f := strings.Fields(text[strings.LastIndexByte(text, ')')+1:])
	if len(f) < 18 {
		return 0
	}
	return number(f[17])
}

// cpuShare is a part of the processor time and the whole of it, in ticks.
type cpuShare struct{ part, total uint64 }

// parseShares reads from /proc/stat what the host took from all cores together,
// and what interrupts took from each core.
func parseShares(text string) (stolen cpuShare, interrupts map[string]cpuShare) {
	interrupts = map[string]cpuShare{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line) // name user nice system idle iowait irq softirq steal
		if len(f) < 9 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		var total uint64
		for _, n := range f[1:9] {
			total += number(n)
		}
		if f[0] == "cpu" {
			stolen = cpuShare{number(f[8]), total}
		} else {
			interrupts[f[0]] = cpuShare{number(f[6]) + number(f[7]), total}
		}
	}
	return stolen, interrupts
}

func share(before, after cpuShare, elapsed float64) float64 {
	if elapsed <= 0 || before.total == 0 || after.total <= before.total || after.part < before.part {
		return 0
	}
	return min(float64(after.part-before.part)/float64(after.total-before.total), 1)
}

// parseRefaults returns how many pages were needed again soon after they had
// been thrown out, or -1 when the kernel does not count them.
func parseRefaults(text string) int64 {
	n := int64(-1)
	for _, line := range strings.Split(text, "\n") {
		switch name, value, _ := strings.Cut(line, " "); name {
		// Before Linux 5.9 there was one counter, later there are two.
		case "workingset_refault", "workingset_refault_anon", "workingset_refault_file":
			n = max(n, 0) + int64(number(value))
		}
	}
	return n
}

func parseMemory(text string) (swapSize, swapUsed, kernel, unwritten uint64) {
	var free uint64
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch n := number(f[1]) * 1024; f[0] {
		case "SwapTotal:":
			swapSize = n
		case "SwapFree:":
			free = n
		case "SUnreclaim:":
			kernel = n
		case "Dirty:", "Writeback:":
			unwritten += n
		}
	}
	return swapSize, swapSize - min(free, swapSize), kernel, unwritten
}

type tcpCounts struct {
	out, again uint64
	known      bool
}

// parseTCP reads /proc/net/snmp, where a line of names comes before the line of
// numbers.
func parseTCP(text string) tcpCounts {
	var names []string
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "Tcp:" {
			continue
		}
		if names == nil {
			names = f
			continue
		}
		out, again := slices.Index(names, "OutSegs"), slices.Index(names, "RetransSegs")
		if out < 0 || again < 0 || out >= len(f) || again >= len(f) {
			break
		}
		return tcpCounts{number(f[out]), number(f[again]), true}
	}
	return tcpCounts{}
}

// resent returns the packets per second and the part of them that was sent
// again. OutSegs leaves those out (RFC 1213), so they are added.
func resent(before, after tcpCounts, elapsed float64) (sent, share float64) {
	if !before.known || !after.known || elapsed <= 0 || after.out < before.out || after.again < before.again {
		return 0, 0
	}
	all := float64(after.out - before.out + after.again - before.again)
	if all == 0 {
		return 0, 0
	}
	return all / elapsed, float64(after.again-before.again) / all
}

// space returns the bytes that are free for ordinary users where a folder is, and all bytes
// there, or 0 and 0 where that means nothing.
func space(folder string) (free, size uint64) {
	var fs syscall.Statfs_t
	// A system on a read-only image is always full. What lives in memory has other limits.
	const readOnly, inMemory = 1, 0x01021994
	if syscall.Statfs(folder, &fs) != nil || fs.Flags&readOnly != 0 || int64(fs.Type) == inMemory {
		return 0, 0
	}
	unit := uint64(fs.Frsize)
	if unit == 0 {
		unit = uint64(fs.Bsize)
	}
	return uint64(fs.Bavail) * unit, uint64(fs.Blocks) * unit
}
