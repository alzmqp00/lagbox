package sample

import (
	"syscall"
	"unsafe"
)

// The performance counters of Windows take a third of a second to load, and on some
// computers they are damaged. So only things that nobody else tells come from
// there, and without them they stay unknown.

var (
	pdh        = syscall.NewLazyDLL(systemFile("pdh.dll"))
	pdhOpen    = pdh.NewProc("PdhOpenQueryW")
	pdhAdd     = pdh.NewProc("PdhAddEnglishCounterW") // English names work on every language of Windows
	pdhCollect = pdh.NewProc("PdhCollectQueryData")
	pdhValues  = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhClose   = pdh.NewProc("PdhCloseQuery")
)

type counters struct {
	query   uintptr
	handles map[string]uintptr
}

func loadCounters() *counters {
	c := &counters{handles: map[string]uintptr{}}
	if code, _, _ := pdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&c.query))); code != 0 {
		return c
	}
	for name, path := range map[string]string{
		"speed":       `\Processor Information(_Total)\% Processor Performance`,
		"gpu":         `\GPU Engine(*)\Utilization Percentage`,
		"limit":       `\Processor Information(_Total)\% Performance Limit`,
		"temperature": `\Thermal Zone Information(*)\Temperature`,
		"reasons":     `\Thermal Zone Information(*)\Throttle Reasons`,
		"passive":     `\Thermal Zone Information(*)\% Passive Limit`,
		"watts":       `\Energy Meter(*)\Power`,
		"dedicated":   `\GPU Adapter Memory(*)\Dedicated Usage`,
		"shared":      `\GPU Adapter Memory(*)\Shared Usage`,
		"repurposed":  `\Memory\Transition Pages RePurposed/sec`,
		"sent4":       `\TCPv4\Segments Sent/sec`,
		"sent6":       `\TCPv6\Segments Sent/sec`,
		"resent4":     `\TCPv4\Segments Retransmitted/sec`,
		"resent6":     `\TCPv6\Segments Retransmitted/sec`,
	} {
		p, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		var handle uintptr
		if code, _, _ := pdhAdd.Call(c.query, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&handle))); code == 0 {
			c.handles[name] = handle
		}
	}
	c.collect()
	return c
}

func (c *counters) collect() { pdhCollect.Call(c.query) }

func (c *counters) close() { pdhClose.Call(c.query) }

// values reads one counter for all its instances and leaves out those that are zero.
// It returns nil when the counter is not there.
func (c *counters) values(name string) map[string]float64 {
	handle, ok := c.handles[name]
	if !ok {
		return nil
	}
	const asDouble, moreData = 0x200, 0x800007D2
	type item struct {
		name   *uint16
		status uint32
		_      uint32
		value  float64
	}
	var size, count uint32
	if code, _, _ := pdhValues.Call(handle, asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0); code != moreData || size == 0 {
		return nil
	}
	buffer := make([]item, size/uint32(unsafe.Sizeof(item{}))+1)
	if code, _, _ := pdhValues.Call(handle, asDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buffer[0]))); code != 0 {
		return nil
	}
	out := map[string]float64{}
	for _, i := range buffer[:count] {
		if i.status <= 1 && i.value != 0 { // valid data, or new data
			out[text(i.name, -1)] = i.value
		}
	}
	return out
}

func first(values map[string]float64, scale float64) float64 {
	for _, v := range values {
		return v / scale
	}
	return -1
}
