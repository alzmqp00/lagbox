package sample

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

// Every connection that a program opens needs a port of its own on this computer, and so
// does every question about the address of a website. Windows has 16,384 of them for that,
// the ones from 49,152 on. When they are gone, nothing new can connect: it looks as if the
// network were broken, and no task manager shows why.
//
// Windows tells which program holds which port. lagbox only counts them. It throws the
// addresses away, and it does not open any connection.
const firstPort = 1<<16 - AllPorts

var (
	iphlpapi = syscall.NewLazyDLL(systemFile("iphlpapi.dll"))
	tcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	udpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

// portTable says how the answer for one kind of address is laid out: a number of rows, and
// then rows of so many bytes with the port and the owner at these places.
type portTable struct {
	ask               *syscall.LazyProc
	family, kind      uintptr
	row, port, holder int
}

// TCP and UDP have ports of their own. Within each, both versions of IP share them.
var portTables = [2][2]portTable{
	{{tcpTable, 2, 5, 24, 8, 20}, {tcpTable, 23, 5, 56, 20, 52}}, // MIB_TCPROW_OWNER_PID, MIB_TCP6ROW_OWNER_PID
	{{udpTable, 2, 1, 12, 4, 8}, {udpTable, 23, 1, 28, 20, 24}},  // MIB_UDPROW_OWNER_PID, MIB_UDP6ROW_OWNER_PID
}

// askPorts returns the part of the ports that is in use, of TCP or of UDP, whichever has less
// left, and how many of those each process holds.
func askPorts() (share float64, held map[uint64]int) {
	for _, protocol := range portTables {
		taken, by := map[uint16]bool{}, map[uint64]int{}
		for _, t := range protocol {
			t.count(t.read(), taken, by)
		}
		if s := float64(len(taken)) / AllPorts; s > share {
			share, held = s, by
		}
	}
	return share, held
}

func (t portTable) read() []byte {
	if t.ask.Find() != nil {
		return nil
	}
	b := make([]byte, 1<<14)
	for range 4 { // it can grow between two calls
		size := uint32(len(b))
		const unsorted, tooSmall = 0, uintptr(syscall.ERROR_INSUFFICIENT_BUFFER)
		switch status, _, _ := t.ask.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), unsorted, t.family, t.kind, 0); status {
		case 0:
			return b[:min(int(size), len(b))]
		case tooSmall:
			b = make([]byte, int(size)+1<<14)
		default:
			return nil
		}
	}
	return nil
}

func (t portTable) count(b []byte, taken map[uint16]bool, by map[uint64]int) {
	if len(b) < 4 {
		return
	}
	rows := int(binary.LittleEndian.Uint32(b))
	for i := range min(rows, (len(b)-4)/t.row) {
		row := b[4+i*t.row:]
		port := binary.BigEndian.Uint16(row[t.port:]) // as it travels through the network
		if port < firstPort || taken[port] {
			continue
		}
		taken[port] = true
		by[uint64(binary.LittleEndian.Uint32(row[t.holder:]))]++
	}
}
