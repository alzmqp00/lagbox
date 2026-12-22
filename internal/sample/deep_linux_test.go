package sample

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// tree writes files below a folder that stands for "/".
func tree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLaptopThatThrottles(t *testing.T) {
	root := t.TempDir()
	const throttle = "sys/devices/system/cpu/cpu0/thermal_throttle/"
	const policy = "sys/devices/system/cpu/cpufreq/policy0/"
	const rapl = "sys/class/powercap/intel-rapl:0/"
	const mmio = "sys/class/powercap/intel-rapl-mmio:0/"
	const power = "sys/class/power_supply/"
	tree(t, root, map[string]string{
		throttle + "core_throttle_count":                   "10",
		throttle + "core_throttle_total_time_ms":           "1000",
		throttle + "package_throttle_count":                "20",
		throttle + "package_throttle_total_time_ms":        "3000",
		"sys/class/hwmon/hwmon0/name":                      "acpitz",
		"sys/class/hwmon/hwmon0/temp1_input":               "119000",
		"sys/class/hwmon/hwmon1/name":                      "coretemp",
		"sys/class/hwmon/hwmon1/temp1_input":               "97000",
		"sys/class/hwmon/hwmon1/temp2_input":               "95000",
		"sys/class/hwmon/hwmon1/temp3_input":               "255000",
		rapl + "name":                                      "package-0",
		rapl + "enabled":                                   "1",
		rapl + "constraint_0_name":                         "long_term",
		rapl + "constraint_0_power_limit_uw":               "45000000",
		rapl + "constraint_1_name":                         "short_term",
		rapl + "constraint_1_power_limit_uw":               "20000000",
		rapl + "energy_uj":                                 "999000000",
		rapl + "max_energy_range_uj":                       "1000000000",
		mmio + "name":                                      "package-0",
		mmio + "constraint_0_name":                         "long_term",
		mmio + "constraint_0_power_limit_uw":               "28000000",
		"sys/class/powercap/intel-rapl:0:0/name":           "core",
		policy + "scaling_driver":                          "intel_pstate",
		policy + "scaling_governor":                        "powersave",
		policy + "scaling_max_freq":                        "4700000",
		policy + "cpuinfo_max_freq":                        "4700000",
		"sys/devices/system/cpu/intel_pstate/no_turbo":     "0",
		"sys/devices/system/cpu/intel_pstate/max_perf_pct": "100",
		power + "AC/type":                                  "Mains",
		power + "AC/online":                                "1",
		power + "BAT0/type":                                "Battery",
		power + "BAT0/status":                              "Charging",
		power + "hidpp_0/type":                             "Battery",
		power + "hidpp_0/scope":                            "Device",
		power + "hidpp_0/status":                           "Discharging",
		"sys/class/hwmon/readme":                           "",
		"sys/class/thermal/x/empty":                        "",
	})
	d := newDeep(root)
	at := time.Unix(1000, 0)
	want := Power{Heat: 97, MaxWatts: 28}
	if got := d.power(at, 0); got == nil || *got != want {
		t.Fatalf("first reading: got %+v, want %+v", got, want)
	}
	tree(t, root, map[string]string{
		throttle + "package_throttle_count":         "25",
		throttle + "package_throttle_total_time_ms": "5000",
		throttle + "core_throttle_total_time_ms":    "1500",
		rapl + "energy_uj":                          "139000000",
	})
	want.Hot, want.Watts = 0.4, 28
	if got := d.power(at.Add(5*time.Second), 5); got == nil || *got != want {
		t.Fatalf("throttling: got %+v, want %+v", got, want)
	}
	// The processor is still slowed down: the count grows, the time does not yet.
	tree(t, root, map[string]string{throttle + "package_throttle_count": "26"})
	if got := d.power(at.Add(10*time.Second), 5); got.Hot != 0.01 {
		t.Fatalf("only a count: got %+v", got)
	}
	// A charger that is too weak, noticed once the settings are read again.
	tree(t, root, map[string]string{power + "BAT0/status": "Discharging", power + "BAT0/power_now": "14500000", "sys/firmware/acpi/platform_profile": "quiet"})
	if got := d.power(at.Add(15*time.Second), 5); got.Draining {
		t.Fatalf("settings were read again too soon: %+v", got)
	}
	if got := d.power(at.Add(20*time.Second), 5); !got.Draining || got.Battery || got.Saving != "efficiency mode" || got.Hot != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestDesktopWithAMD(t *testing.T) {
	root := t.TempDir()
	const policy = "sys/devices/system/cpu/cpufreq/policy0/"
	tree(t, root, map[string]string{
		"sys/class/hwmon/hwmon2/name":          "k10temp",
		"sys/class/hwmon/hwmon2/temp1_input":   "88000",
		"sys/class/hwmon/hwmon2/temp1_label":   "Tctl",
		"sys/class/hwmon/hwmon2/temp2_input":   "61000",
		"sys/class/hwmon/hwmon2/temp2_label":   "Tdie",
		policy + "scaling_driver":              "amd-pstate-epp",
		policy + "scaling_governor":            "powersave",
		policy + "scaling_max_freq":            "5000000",
		policy + "cpuinfo_max_freq":            "5000000",
		"sys/devices/system/cpu/cpufreq/boost": "1",
	})
	d := newDeep(root)
	if got := d.power(time.Unix(1000, 0), 5); got == nil || *got != (Power{Heat: 61}) {
		t.Fatalf("got %+v", got)
	}
}

func TestThermalZoneInsteadOfHwmon(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"sys/class/thermal/thermal_zone0/type": "acpitz",
		"sys/class/thermal/thermal_zone0/temp": "120000",
		"sys/class/thermal/thermal_zone1/type": "cpu-thermal",
		"sys/class/thermal/thermal_zone1/temp": "72000",
	})
	if got := newDeep(root).heat(); got != 72 {
		t.Errorf("got %v", got)
	}
}

func TestVirtualMachineWithNothing(t *testing.T) {
	d := newDeep(t.TempDir())
	var out Deep
	d.read(&out, time.Unix(1000, 0), 0, "", "", "", "vda", 1)
	d.read(&out, time.Unix(1005, 0), 5, "", "", "", "vda", 1)
	out.SystemFree, out.SystemSize = 0, 0 // of the folder for tests
	if !reflect.DeepEqual(out, Deep{}) {
		t.Errorf("got %+v", out)
	}
}

func TestCountersOfTheKernel(t *testing.T) {
	root := t.TempDir()
	snmp := func(out, again int) string {
		return "Ip: Forwarding\nIp: 1\nTcp: RtoAlgorithm ActiveOpens InSegs OutSegs RetransSegs InErrs\nTcp: 1 5 100 " +
			strconv.Itoa(out) + " " + strconv.Itoa(again) + " 0\nUdp: InDatagrams\nUdp: 7"
	}
	tree(t, root, map[string]string{"proc/net/snmp": snmp(1000, 10)})
	stat := "cpu  100 0 100 700 0 0 0 100 0 0\ncpu0 50 0 50 400 0 0 0 0 0 0\ncpu1 50 0 50 300 0 0 0 100 0 0\nintr 5\n"
	meminfo := "SwapTotal: 4000 kB\nSwapFree: 1000 kB\nSUnreclaim: 300 kB\nDirty: 20 kB\nWriteback: 5 kB\nWritebackTmp: 9 kB\n"
	d := newDeep(root)
	var out Deep
	d.read(&out, time.Unix(1000, 0), 0, stat, meminfo, "workingset_refault_anon 100\nworkingset_refault_file 200\n", "", -1)
	if out.Stolen != 0 || out.Thrash != 0 || out.Sent != 0 {
		t.Fatalf("rates from one reading: %+v", out)
	}
	if out.SwapSize != 4000<<10 || out.SwapUsed != 3000<<10 || out.Kernel != 300<<10 || out.Unwritten != 25<<10 {
		t.Fatalf("memory: %+v", out)
	}
	tree(t, root, map[string]string{"proc/net/snmp": snmp(1900, 110)})
	stat = "cpu  200 0 100 1300 0 0 0 400 0 0\ncpu0 100 0 50 600 0 100 150 0 0 0\ncpu1 100 0 50 700 0 0 0 400 0 0\n"
	out = Deep{}
	d.read(&out, time.Unix(1005, 0), 5, stat, meminfo, "workingset_refault_anon 600\nworkingset_refault_file 700\n", "", -1)
	if out.Stolen != 0.3 || out.Drivers != 0.5 || out.Thrash != 200 || out.Sent != 200 || out.Resent != 0.1 {
		t.Fatalf("got %+v", out)
	}
	out = Deep{}
	d.read(&out, time.Unix(1010, 0), 5, "cpu  1 0 1 1 0 0 0 0\n", "", "workingset_refault 5\n", "", -1)
	if out.Stolen != 0 || out.Thrash != 0 || out.Drivers != 0 {
		t.Fatalf("counters that went back: %+v", out)
	}
	if got := parseRefaults("workingset_refault 41\nworkingset_activate 3\n"); got != 41 {
		t.Errorf("old kernel: %d", got)
	}
}

func TestPowerCounter(t *testing.T) {
	for _, c := range []struct {
		before, after, wraps uint64
		want                 float64
	}{
		{0, 50e6, 100e6, 10},
		{90e6, 40e6, 100e6, 10},
		{90e6, 40e6, 0, 0},
	} {
		if got := power(c.before, c.after, c.wraps, 5); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestSettings(t *testing.T) {
	passive := []policy{{"intel_cpufreq", "powersave", 2000, 4000}}
	for _, c := range []struct {
		profile, noTurbo, boost string
		policies                []policy
		want                    string
	}{
		{"low-power", "1", "", nil, "efficiency mode"},
		{"balanced", "1", "", nil, "power plan"},
		{"", "", "0", nil, "power plan"},
		{"", "", "", passive, "power plan"},
		{"", "", "", []policy{{"amd-pstate", "powersave", 0, 0}}, "power plan"},
		{"performance", "0", "1", []policy{{"intel_pstate", "powersave", 0, 0}}, ""},
		{"", "", "", []policy{{"acpi-cpufreq", "schedutil", 0, 0}}, ""},
	} {
		if got := saving(c.profile, c.noTurbo, c.boost, c.policies); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
	hybrid := []policy{{allowed: 2000, highest: 4000}, {allowed: 2700, highest: 3000}}
	for _, c := range []struct {
		policies    []policy
		percent     uint64
		saves       bool
		limit, plan float64
	}{
		{hybrid, 100, false, 0.9, 0},
		{hybrid, 0, true, 0.9, 0.9},
		{hybrid, 50, false, 0.5, 0.5},
		{nil, 100, true, 0, 0},
	} {
		if limit, plan := limits(c.policies, c.percent, c.saves); limit != c.limit || plan != c.plan {
			t.Errorf("%+v: got %v %v", c, limit, plan)
		}
	}
}

func TestBattery(t *testing.T) {
	bat := supply{kind: "Battery", status: "Discharging", watts: 12}
	trickle := supply{kind: "Battery", status: "Discharging", watts: 0.4}
	mouse := supply{kind: "Battery", status: "Discharging", scope: "Device"}
	for _, c := range []struct {
		name         string
		supplies     []supply
		on, draining bool
	}{
		{"wireless mouse on a desktop", []supply{mouse}, false, false},
		{"on battery", []supply{bat, {kind: "Mains", online: "0"}}, true, false},
		{"socket off, port gives power away", []supply{bat, {kind: "Mains", online: "0"}, {kind: "USB", online: "1"}}, true, false},
		{"weak USB charger", []supply{bat, {kind: "USB", online: "1"}}, false, true},
		{"kept at 80 %", []supply{trickle, {kind: "Mains", online: "1"}}, false, false},
		{"nobody knows how much", []supply{{kind: "Battery", status: "Discharging"}, {kind: "Mains", online: "1"}}, false, false},
		{"full and plugged in", []supply{{kind: "Battery", status: "Full"}, {kind: "Mains", online: "1"}}, false, false},
	} {
		if on, draining := battery(c.supplies); on != c.on || draining != c.draining {
			t.Errorf("%s: got %v %v", c.name, on, draining)
		}
	}
}

func TestDrain(t *testing.T) {
	for _, c := range []struct {
		power, current, voltage string
		want                    float64
	}{{"12500000", "", "", 12.5}, {"", "1500000", "12000000", 18}, {"-6000000", "", "", 6}, {"", "", "", 0}, {"0", "0", "12000000", 0}} {
		if got := drain(c.power, c.current, c.voltage); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestDrives(t *testing.T) {
	root := t.TempDir()
	tree(t, root, map[string]string{
		"sys/block/sda/queue/rotational":                    "1",
		"sys/block/sda/removable":                           "0",
		"sys/block/sda/device/vendor":                       "ATA     ",
		"sys/block/sda/device/model":                        "WDC WD20EZRZ",
		"sys/block/sda/device/hwmon/hwmon3/name":            "drivetemp",
		"sys/block/sda/device/hwmon/hwmon3/temp1_input":     "41000",
		"sys/block/sda/device/hwmon/hwmon3/temp1_max":       "60000",
		"sys/block/nvme0n1/queue/rotational":                "0",
		"sys/block/nvme0n1/device/hwmon1/name":              "nvme",
		"sys/block/nvme0n1/device/hwmon1/temp1_input":       "72850",
		"sys/block/nvme0n1/device/hwmon1/temp1_max":         "65261850",
		"sys/block/nvme1n1/device/device/hwmon/hwmon4/name": "nvme",

		"sys/block/nvme1n1/device/device/hwmon/hwmon4/temp1_input": "45000",
	})
	d := newDeep(root)
	at := time.Unix(1000, 0)
	for name, want := range map[string]Drive{
		"sda":     {Spins: true, Heat: 41, TooHot: 60},
		"nvme0n1": {Heat: 72.85},
		"nvme1n1": {Heat: 45},
	} {
		if got := d.disk(at, name, 0.9); got == nil || *got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	// A resting hard disk is left alone.
	if got := d.disk(at.Add(time.Minute), "sda", 0); got == nil || *got != (Drive{Spins: true}) {
		t.Errorf("resting: got %+v", got)
	}
	if got := d.disk(at, "", 0); got != nil {
		t.Errorf("without a disk: got %+v", got)
	}
	for _, c := range []struct{ name, removable, vendor, model string }{
		{"vda", "0", "0x1af4", ""},
		{"sda", "0", "QEMU", "QEMU HARDDISK"},
		{"sda", "0", "Msft", "Virtual Disk"},
		{"sda", "0", "ATA", "VBOX HARDDISK"},
		{"sdb", "1", "SanDisk", "Ultra"},
	} {
		if spins(c.name, "1", c.removable, c.vendor, c.model) {
			t.Errorf("%+v does not spin", c)
		}
	}
}

func TestProgramsThatStandStill(t *testing.T) {
	stat := func(name, state string, faults int) string {
		return "7 (" + name + ") " + state + " 1 7 7 0 -1 4194560 500 0 " + strconv.Itoa(faults) + " 0 150 50 0 0 20 0 1 0 8888 1000000 250\n"
	}
	d := newDeep(t.TempDir())
	same := times{started: 8888, ticks: 200, read: -1, write: -1}
	moved := times{started: 8888, ticks: 200, read: 4096, write: 0}
	round := func(elapsed float64, slowRead times) (rate float64, stuck []string) {
		// cp waits on a network drive that is gone, tar only on a slow disk.
		d.process(1, stat("cp", "D", 2), same, elapsed)
		d.process(2, stat("cp", "D", 2), same, elapsed)
		d.process(3, stat("tar", "D", 2), slowRead, elapsed)
		d.process(4, stat("sleep", "S", 2), same, elapsed)
		rate = d.process(5, stat("firefox", "D", 2+int(slowRead.read)/4096*50), same, elapsed)
		return rate, d.turn()
	}
	if _, got := round(0, same); got != nil {
		t.Fatalf("one reading is not enough: %v", got)
	}
	rate, got := round(5, moved)
	if rate != 10 || !reflect.DeepEqual(got, []string{"cp"}) {
		t.Fatalf("got %v %v", rate, got)
	}
	if _, got := round(0.01, moved); got != nil {
		t.Fatalf("a very short interval: %v", got)
	}
	// The number of a finished process is used again.
	other := same
	other.started++
	d.process(1, stat("cp", "D", 2), other, 5)
	if got := d.turn(); got != nil {
		t.Fatalf("another process: %v", got)
	}
}
