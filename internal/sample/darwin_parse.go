package sample

// What macOS hands out as bytes, turned into values. No system calls here, so
// that it can be tested on every system. All Macs that Go supports are
// little-endian. The layouts are those of Apple's kernel, xnu:
// https://github.com/apple-oss-distributions/xnu

import (
	"bytes"
	"encoding/binary"
	"strings"
)

const (
	macBSDInfoSize = 136 // struct proc_bsdinfo, bsd/sys/proc_info.h
	macRusageSize  = 160 // struct rusage_info_v2, bsd/sys/resource.h
	macSwapSize    = 32  // struct xsw_usage, bsd/sys/sysctl.h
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
	name   string // pbi_name, or the shorter pbi_comm when that is empty
	parent uint64 // pbi_ppid
}

func parseMacProcess(b []byte) (p macProcess) {
	if len(b) < macBSDInfoSize {
		return p
	}
	p.parent = uint64(binary.LittleEndian.Uint32(b[16:]))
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
