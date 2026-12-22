package sample

// What macOS hands out as bytes, turned into values. No system calls here, so
// that it can be tested on every system. All Macs that Go supports are
// little-endian. The layouts are those of Apple's kernel, xnu:
// https://github.com/apple-oss-distributions/xnu

import (
	"bytes"
	"encoding/binary"
	"strings"
	"time"
)

const (
	macBSDInfoSize = 136 // struct proc_bsdinfo, bsd/sys/proc_info.h
	macRusageSize  = 160 // struct rusage_info_v2, bsd/sys/resource.h
	macSwapSize    = 32  // struct xsw_usage, bsd/sys/sysctl.h
	macPagesSize   = 152 // struct vm_statistics64, osfmk/mach/vm_statistics.h
)

type macUsage struct {
	ticks   uint64 // processor time, user and system, in ticks of the timebase
	pageIns uint64
	memory  uint64 // ri_phys_footprint, "Memory" in Activity Monitor
	started uint64
	read    uint64 // bytes
	written uint64
}

func parseMacRusage(b []byte) (macUsage, bool) {
	if len(b) < macRusageSize {
		return macUsage{}, false
	}
	at := func(offset int) uint64 { return binary.LittleEndian.Uint64(b[offset:]) }
	return macUsage{
		ticks:   at(16) + at(24), // ri_user_time, ri_system_time
		pageIns: at(48),          // ri_pageins
		memory:  at(72),          // ri_phys_footprint
		started: at(80),          // ri_proc_start_abstime
		read:    at(144),         // ri_diskio_bytesread
		written: at(152),         // ri_diskio_byteswritten
	}, true
}

type macProcess struct {
	name    string // pbi_name, or the shorter pbi_comm when that is empty
	parent  uint64 // pbi_ppid
	started time.Time
}

func parseMacProcess(b []byte) (p macProcess) {
	if len(b) < macBSDInfoSize {
		return p
	}
	p.parent = uint64(binary.LittleEndian.Uint32(b[16:]))
	p.started = time.Unix(int64(binary.LittleEndian.Uint64(b[120:])), int64(binary.LittleEndian.Uint64(b[128:]))*1000) // pbi_start_tvsec, pbi_start_tvusec
	for _, field := range [][]byte{b[64:96], b[48:64]} {
		name, _, _ := bytes.Cut(field, []byte{0})
		if len(name) > 0 {
			p.name = string(name)
			break
		}
	}
	return p
}

var macNames = map[string]string{
	"com.apple.WebKit.WebContent": "Web pages (WebKit)",
	"Dock":                        "macOS desktop",
	"Finder":                      "macOS Finder",
	"photoanalysisd":              "macOS Photos",
	"mdworker":                    "macOS Spotlight",
	"mdworker_shared":             "macOS Spotlight",
}

// macName counts the helpers of an application as that application: closing it
// is what a person can do. The kernel cuts long names, so only the start of
// "Helper (Renderer)" can be relied on.
func macName(name string) string {
	if known, ok := macNames[name]; ok {
		return known
	}
	if app, _, ok := strings.Cut(name, " Helper"); ok && app != "" {
		name = app
	}
	return display(name)
}

// parseMacNumber reads an integer of the given size from what syscall.Sysctl
// returns. That function drops one final zero byte, which is put back here.
func parseMacNumber(value string, size int) (uint64, bool) {
	if len(value) != size && len(value) != size-1 {
		return 0, false
	}
	var b [8]byte
	copy(b[:], value)
	return binary.LittleEndian.Uint64(b[:]), true
}

// parseMacSwap returns the size of the swap files and how much of them is used.
func parseMacSwap(value string) (total, used uint64, ok bool) {
	if len(value) != macSwapSize && len(value) != macSwapSize-1 {
		return 0, 0, false
	}
	var b [macSwapSize]byte
	copy(b[:], value)
	total = binary.LittleEndian.Uint64(b[0:]) // xsu_total
	used = binary.LittleEndian.Uint64(b[16:]) // xsu_used
	return total, used, used <= total
}

// macCommit is how much of memory and swap together is in use, as on Linux. macOS
// makes swap files only when it needs them, so before that it says nothing.
func macCommit(total, available, swapTotal, swapUsed uint64) float64 {
	if total == 0 || swapTotal == 0 {
		return -1
	}
	return float64(total-min(available, total)+swapUsed) / float64(total+swapTotal)
}

// macLoad is the processor time of all cores together: user, system, idle and nice.
type macLoad [4]uint32

// since returns how busy the processor was, 0 to 1, or -1. The counters begin again from
// zero after some weeks, which the subtraction of unsigned numbers does not mind.
func (now macLoad) since(before macLoad) float64 {
	var spent [4]float64
	sum := 0.0
	for i := range now {
		spent[i] = float64(now[i] - before[i])
		sum += spent[i]
	}
	if sum == 0 {
		return -1
	}
	return 1 - spent[2]/sum
}

// macPages is what has happened to memory since the computer was started, in pages.
type macPages struct{ in, out, unpacked, packed uint64 }

func parseMacPages(b []byte) macPages {
	if len(b) < macPagesSize {
		return macPages{}
	}
	at := func(offset int) uint64 { return binary.LittleEndian.Uint64(b[offset:]) }
	return macPages{unpacked: at(96), packed: at(104), in: at(112), out: at(120)} // decompressions, compressions, swapins, swapouts
}

// macDisk is what a disk has done since the computer was started.
type macDisk struct {
	requests    uint64
	read        uint64 // bytes
	written     uint64
	nanoseconds uint64 // that all requests together took
}

// fillMacDisks writes down the busiest disk, and what all of them have moved. active is
// how often a disk had done something when somebody looked, of so many looks.
func fillMacDisks(s *Snapshot, before, after map[uint64]macDisk, active map[uint64]int, looks int, elapsed float64) {
	for id, now := range after {
		old, ok := before[id]
		if !ok || now.requests < old.requests || now.nanoseconds < old.nanoseconds || now.read < old.read || now.written < old.written {
			continue // it has just been plugged in
		}
		took := float64(now.nanoseconds-old.nanoseconds) / 1e9
		busy, delay := min(took/elapsed, 1), time.Duration(0)
		if looks > 0 {
			busy = min(busy, float64(active[id])/float64(looks))
		}
		if n := now.requests - old.requests; n > 0 {
			delay = time.Duration(took / float64(n) * 1e9)
		}
		if s.DiskBusy < 0 || busy > s.DiskBusy {
			s.DiskBusy, s.DiskDelay = busy, delay
		}
		s.DiskRead = max(s.DiskRead, 0) + float64(now.read-old.read)/elapsed
		s.DiskWrite = max(s.DiskWrite, 0) + float64(now.written-old.written)/elapsed
	}
}

// heavyHeat is the level of heat from which on macOS slows the computer down noticeably.
const heavyHeat = 2

// creditMac explains the processor time that no program in the list has used. On macOS
// that can be a program that has ended, or one that we may not look into. If those that
// came and went were hard at work, it was them: they are usually seen too young, and so
// for less than half of what they do. Otherwise it was the system.
func creditMac(before, all []process, missing float64) []process {
	if missing <= 0 {
		return all
	}
	brief := 0.0
	for _, p := range cameOrWent(before, all) {
		brief += p.pace
	}
	if brief >= missing/4 {
		return credit(before, all, missing)
	}
	return append(credit(before, all, brief), process{name: MacOwn, cpu: missing - brief})
}
