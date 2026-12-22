package sample

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestLayoutOfDeepStructures(t *testing.T) {
	var c coreTimes
	var p adapterPerf
	var a adapterCaps
	for name, x := range map[string][2]uintptr{
		"core": {unsafe.Sizeof(c), 48}, "dpc": {unsafe.Offsetof(c.dpc), 24},
		"temperature": {unsafe.Offsetof(p.temperature), 56}, "maxTemperature": {unsafe.Offsetof(a.maxTemperature), 28},
	} {
		if x[0] != x[1] {
			t.Errorf("%s: %d, want %d", name, x[0], x[1])
		}
	}
}

func TestDriversAndMemory(t *testing.T) {
	before := []coreTimes{{dpc: 100, interrupt: 100}, {dpc: 0}}
	after := []coreTimes{{dpc: 100 + 1e6, interrupt: 100}, {dpc: 2e6, interrupt: 1e6}}
	if got, sum := drivers(before, after, 1); !near(got, 0.3) || !near(sum, 0.4) {
		t.Errorf("the worst core: %v", got)
	}
	if a, b := drivers(nil, after, 1); a != 0 || b != 0 {
		t.Error("something without an earlier reading")
	}
	if a, b := drivers(before, after, 0); a != 0 || b != 0 {
		t.Error("without two answers nothing is known")
	}

	b := make([]byte, 72)
	for i, v := range []uint32{32, 100, 10, 50} {
		binary.LittleEndian.PutUint32(b[4*i:], v)
	}
	for i, v := range []uint32{0, 200, 5, 9} {
		binary.LittleEndian.PutUint32(b[32+4*i:], v)
	}
	if size, used := pageFiles(b, 4096); size != 300*4096 || used != 15*4096 {
		t.Errorf("two page files: %d %d", size, used)
	}
	if size, _ := pageFiles(nil, 4096); size != 0 {
		t.Error("no page file")
	}

	const gb = 1 << 30
	if hidden(16*gb, 16*gb-200<<20) != 0 || hidden(16*gb, 12*gb) != 4*gb || hidden(0, gb) != 0 || hidden(gb, 0) != 0 {
		t.Error("hidden memory")
	}
	if thrash(5000, 20) != 20 || thrash(10, 800) != 10 || thrash(10, -1) != 0 {
		t.Error("thrashing needs both")
	}
	if !near(resent(95, 5), 0.05) || resent(0, 5) != 0 || resent(10, 0) != 0 {
		t.Error("resent packets")
	}
}

func TestProcessorOfALaptop(t *testing.T) {
	heat := hottest(map[string]float64{"a": 273.15 + 92, "b": 301, "broken": 3000, "cold": 273.15})
	if !near(heat, 92) {
		t.Errorf("heat %v", heat)
	}
	passive := map[string]float64{"cpu": 60, "skin": 30, "other": 100}
	if hot, starved := throttling(map[string]float64{"cpu": 1, "skin": 2}, passive); !near(hot, 0.4) || !starved {
		t.Errorf("hot %v starved %v", hot, starved)
	}
	if hot, starved := throttling(map[string]float64{"other": 3}, passive); !near(hot, 0.01) || !starved {
		t.Errorf("both reasons at full speed: %v %v", hot, starved)
	}
	if hot, _ := throttling(map[string]float64{"gone": 1}, nil); !near(hot, 0.01) {
		t.Errorf("without the limit: %v", hot)
	}
	if hot, starved := throttling(nil, passive); hot != 0 || starved {
		t.Error("no reason, no throttling")
	}
	got := watts(map[string]float64{"RAPL_Package0_PKG": 45000, "rapl_package1_pkg": 5000, "RAPL_Package0_PP0": 30000, "_Total": 9})
	if !near(got, 50) {
		t.Errorf("watts %v", got)
	}

	for want, x := range map[string][3]bool{
		"battery saver": {true, true, true}, "power plan": {false, true, true}, "efficiency mode": {false, false, true}, "": {},
	} {
		if got := saving(x[0], x[1], x[2]); got != want {
			t.Errorf("%v: %q, want %q", x, got, want)
		}
	}
	if capOf(100) != 0 || capOf(0) != 0 || !near(capOf(70), 0.7) {
		t.Error("cap")
	}
	// AcOnLine, BatteryPresent, Charging, Discharging
	battery := func(plugged, charging, emptying byte, milliwatts int32) (state [32]byte) {
		state[0], state[1], state[2], state[3] = plugged, 1, charging, emptying
		binary.LittleEndian.PutUint32(state[16:], uint32(milliwatts))
		return state
	}
	if !draining(battery(1, 0, 1, -21000)) || draining(battery(0, 0, 1, -21000)) || draining(battery(1, 1, 0, 30000)) || draining([32]byte{1}) ||
		draining(battery(1, 0, 1, -900)) || draining(battery(1, 0, 1, math.MinInt32)) {
		t.Error("draining")
	}
}

func TestAnswersOfDisks(t *testing.T) {
	b := make([]byte, 40)
	put := func(at int, v int) { binary.LittleEndian.PutUint16(b[at:], uint16(v)) }
	put(8, 88)
	put(10, 86)
	put(12, 1)
	put(26, 38)
	if heat, hot := temperature(b); heat != 38 || hot != 86 {
		t.Errorf("temperature %v %v", heat, hot)
	}
	put(26, 0x8000) // not reported
	put(10, 0)
	if heat, hot := temperature(b); heat != 0 || hot != 88 {
		t.Errorf("only the critical one: %v %v", heat, hot)
	}
	if heat, hot := temperature(nil); heat != 0 || hot != 0 {
		t.Error("no answer")
	}

	answer := make([]byte, 560)
	binary.LittleEndian.PutUint32(answer[24:], 40)
	binary.LittleEndian.PutUint32(answer[28:], 512)
	l := answer[48:]
	l[0] = 8
	binary.LittleEndian.PutUint16(l[1:], 311)
	binary.LittleEndian.PutUint32(l[192:], 3)
	binary.LittleEndian.PutUint32(l[228:], 7)
	log, ok := healthLog(answer)
	if !ok || log.warning != 8 || log.heat != 38 || log.worn != (nvmeHeat{warningMinutes: 3, time2: 7}) {
		t.Errorf("health log %v %+v", ok, log)
	}
	if _, ok := healthLog(answer[:100]); ok {
		t.Error("a short answer")
	}
	binary.LittleEndian.PutUint32(answer[24:], math.MaxUint32)
	if _, ok := healthLog(answer); ok {
		t.Error("an offset outside")
	}

	if slowedSince(log.worn, log.worn) || !slowedSince(log.worn, nvmeHeat{warningMinutes: 3, time2: 8}) || !slowedSince(nvmeHeat{}, nvmeHeat{count1: 1}) {
		t.Error("slowing")
	}
	for _, x := range []struct {
		health  uint32
		warning byte
		want    string
	}{{3, 0, ""}, {0, 0, ""}, {0, 2, ""}, {1, 0, "failing"}, {2, 1, "failing"}, {3, 4, "failing"}, {1, 12, "read-only"}, {3, 1, "worn out"}} {
		if got := failing(x.health, x.warning); got != x.want {
			t.Errorf("%+v: %q", x, got)
		}
	}
}

func TestWhichDiskIsTold(t *testing.T) {
	disks := map[int]*diskState{
		0: {drive: Drive{Heat: 40}},
		1: {drive: Drive{Spins: true}},
		2: {},
	}
	if d := chooseDrive(disks, 1); d == nil || !d.Spins {
		t.Errorf("the busiest: %+v", d)
	}
	if chooseDrive(disks, 2) != nil || chooseDrive(disks, -1) != nil {
		t.Error("nothing is known")
	}
	disks[2].drive.Failing = "worn out"
	disks[0].drive.Failing = "failing"
	if d := chooseDrive(disks, 1); d == nil || d.Failing != "failing" {
		t.Errorf("the worst: %+v", d)
	}
}

func TestGraphicsCards(t *testing.T) {
	const gb = 1 << 30
	intel := adapter{id: 0xC85A, memory: 128 << 20}
	strong := adapter{id: 1<<32 | 0xD000, memory: 4 * gb, maker: nvidia}
	software := adapter{id: 0xfa87, memory: 16 * gb, flags: softwareAdapter}
	apu := adapter{id: 7, memory: 4 * gb, flags: integratedAdapter}
	all := []adapter{intel, software, apu, strong}
	if c, ok := pickCard(all); !ok || c.id != strong.id {
		t.Errorf("card %+v %v", c, ok)
	}
	if _, ok := pickCard([]adapter{intel, software, apu, {id: 8, memory: 4 * gb, maker: 0x1002}}); ok {
		t.Error("there is no card here")
	}

	use := useByCard(map[string]float64{
		"pid_1_luid_0x00000000_0x0000C85A_phys_0_eng_0_engtype_3D":   60,
		"pid_2_luid_0x00000000_0x0000C85A_phys_0_eng_0_engtype_3D":   35,
		"pid_2_luid_0x00000000_0x0000C85A_phys_0_eng_1_engtype_Copy": 5,
		"pid_3_luid_0x00000001_0x0000D000_phys_0_eng_0_engtype_3D":   2,
		"nonsense": 50,
	})
	if !near(use[intel.id], 0.95) || !near(use[strong.id], 0.02) {
		t.Errorf("use %v", use)
	}
	if !resting(strong, all, use) {
		t.Error("the card rests while the chip is full")
	}
	use[strong.id] = 0.4
	if resting(strong, all, use) || resting(strong, all, map[uint64]float64{}) || resting(strong, all, map[uint64]float64{software.id: 1}) {
		t.Error("not resting")
	}

	memory := map[string]float64{"luid_0x00000001_0x0000D000_phys_0": 3 * gb, "luid_0x00000001_0x0000D000_phys_1": gb, "luid_0x00000000_0x0000C85A_phys_0": 5}
	if got := bytesOf(memory, strong.id); got != 4*gb {
		t.Errorf("used %d", got)
	}
	seen := map[uint64]bool{}
	if !unknownCard(memory, []adapter{intel}, seen) || unknownCard(memory, []adapter{intel}, seen) {
		t.Error("a new card is looked for once")
	}
}

// poolCounter is what Performance Monitor calls the non-paged pool.
func poolCounter(t *testing.T) float64 {
	var query, handle uintptr
	if code, _, _ := pdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&query))); code != 0 {
		t.Skip("no performance counters")
	}
	defer pdhClose.Call(query)
	path, _ := syscall.UTF16PtrFromString(`\Memory\Pool Nonpaged Bytes`)
	pdhAdd.Call(query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&handle)))
	c := &counters{query: query, handles: map[string]uintptr{"pool": handle}}
	c.collect()
	return first(c.values("pool"), 1)
}

func TestDeepValuesOfThisComputer(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	w := r.(*windowsReader)
	loaded := <-w.beside.loading // wait for the counters, and put them back
	w.beside.loading <- loaded
	var s Snapshot
	for range 2 {
		time.Sleep(time.Second)
		if s, err = r.Read(); err != nil {
			t.Fatal(err)
		}
	}
	text, _ := json.Marshal(s.Deep)
	t.Logf("%s", text)
	for _, a := range w.beside.deep.adapters {
		t.Logf("adapter %x: %d MB, flags %b", a.id, a.memory>>20, a.flags)
	}
	for n, d := range w.beside.deep.disks {
		t.Logf("disk %d: %+v, worn %+v (%v)", n, d.drive, d.worn, d.before)
	}
	for _, p := range s.Programs {
		t.Logf("%s: faults %.1f/s, reserved %d MB", p.Name, p.Faults, p.Reserved>>20)
	}

	if pool := poolCounter(t); pool > 0 {
		t.Logf("pool counter %.0f", pool)
		if math.Abs(float64(s.Kernel)-pool) > 0.2*pool {
			t.Errorf("kernel %d, the counter says %.0f", s.Kernel, pool)
		}
	}
	if s.Drivers < 0 || s.Drivers > 1 || s.Thrash < 0 || s.Resent < 0 || s.Resent > 1 {
		t.Errorf("implausible shares: %s", text)
	}
	if s.CommitLimit < s.MemTotal/2 || s.SwapUsed > s.SwapSize || s.SystemSize == 0 || s.SystemFree > s.SystemSize || s.Hidden >= s.MemTotal*2 {
		t.Errorf("implausible sizes: %s", text)
	}
	if p := s.Power; p != nil {
		if p.Limit < 0 || p.Limit > 1 || p.Watts != 0 && (p.Watts < 0.5 || p.Watts > 400) || p.Heat != 0 && (p.Heat < 1 || p.Heat > 125) {
			t.Errorf("implausible power: %+v", p)
		}
	}
	if d := s.Drive; d != nil && (d.Heat < 0 || d.Heat > 100) {
		t.Errorf("implausible drive: %+v", d)
	}
	reserved := uint64(0)
	for _, p := range s.Programs {
		reserved += p.Reserved
		if p.Faults < 0 || p.Faults > 1e7 {
			t.Errorf("implausible faults: %+v", p)
		}
	}
	if reserved == 0 || reserved > 2*s.CommitLimit {
		t.Errorf("reserved %d", reserved)
	}

	name, _ := syscall.UTF16PtrFromString("ws2_32.dll")
	if h, _, _ := kernel32.NewProc("GetModuleHandleW").Call(uintptr(unsafe.Pointer(name))); h != 0 {
		t.Error("the network library is loaded")
	}
}
