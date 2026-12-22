package sample

import (
	"sync"
	"unsafe"
)

// host is what macOS says about the whole computer. All of it may be read by everybody,
// unlike the numbers of programs that belong to the system.
type host struct {
	port    uint32
	thermal int32 // where the heat is announced, or -1

	statistics, reads, writes, readBytes, writtenBytes, readTime, writeTime reference
	performance, utilization, activity                                      reference
}

// askHost is asked only once, because what it gets from macOS is never given back.
var askHost = sync.OnceValue(func() *host {
	h := &host{
		port: uint32(machHostSelf.call()), thermal: -1,
		statistics: name("Statistics"), reads: name("Operations (Read)"), writes: name("Operations (Write)"),
		readBytes: name("Bytes (Read)"), writtenBytes: name("Bytes (Write)"), readTime: name("Total Time (Read)"), writeTime: name("Total Time (Write)"),
		performance: name("PerformanceStatistics"), utilization: name("Device Utilization %"), activity: name("GPU Activity(%)"),
	}
	token := new(int32)
	if notifyRegisterCheck != 0 && uint32(notifyRegisterCheck.call(cString("com.apple.system.thermalpressurelevel"), unsafe.Pointer(token))) == 0 {
		h.thermal = *token
	}
	return h
})

// load returns the time of all cores together since the computer was started, in ticks
// that begin again from zero after some weeks.
func (h *host) load() (t macLoad, ok bool) {
	const cpuLoad = 3
	ticks, count := new([4]uint32), new(uint32) // user, system, idle, nice
	*count = uint32(len(ticks))
	if hostStatistics == 0 || uint32(hostStatistics.call(h.port, cpuLoad, unsafe.Pointer(ticks), unsafe.Pointer(count))) != 0 {
		return macLoad{}, false
	}
	return macLoad(*ticks), true
}

func (h *host) memory() (macPages, bool) {
	const vmInfo = 4
	b, count := new([macPagesSize]byte), new(uint32)
	*count = macPagesSize / 4
	if hostStatistics64 == 0 || uint32(hostStatistics64.call(h.port, vmInfo, unsafe.Pointer(b), unsafe.Pointer(count))) != 0 {
		return macPages{}, false
	}
	return parseMacPages(b[:]), true
}

func (h *host) disks() map[uint64]macDisk {
	out := map[uint64]macDisk{}
	devices("IOBlockStorageDriver", h.statistics, func(id uint64, value reference) {
		get := func(key reference) uint64 {
			n, _ := value.number(key)
			return uint64(max(n, 0))
		}
		out[id] = macDisk{requests: get(h.reads) + get(h.writes), read: get(h.readBytes), written: get(h.writtenBytes), nanoseconds: get(h.readTime) + get(h.writeTime)}
	})
	return out
}

// graphics returns how busy the busiest graphics chip is, 0 to 1, or -1.
func (h *host) graphics() float64 {
	busiest := -1.0
	devices("IOAccelerator", h.performance, func(_ uint64, value reference) {
		for _, key := range []reference{h.utilization, h.activity} {
			if n, ok := value.number(key); ok && n >= 0 && n <= 100 {
				busiest = max(busiest, float64(n)/100)
			}
		}
	})
	return busiest
}

// heat returns how much macOS slows the computer down because of heat: 0 is not at all,
// 1 moderate, 2 heavy and more for worse. It is -1 when it does not say.
func (h *host) heat() int {
	if h.thermal < 0 || notifyGetState == 0 {
		return -1
	}
	state := new(uint64)
	if uint32(notifyGetState.call(int(h.thermal), unsafe.Pointer(state))) != 0 || *state > 4 {
		return -1
	}
	return int(*state)
}
