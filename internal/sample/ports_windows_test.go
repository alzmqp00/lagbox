package sample

import (
	"encoding/binary"
	"net"
	"os"
	"testing"
)

func TestCountingPorts(t *testing.T) {
	_, before := askPorts()
	const many = 300
	for range many {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	udp := map[uint64]int{}
	taken := map[uint16]bool{}
	for _, table := range portTables[1] {
		table.count(table.read(), taken, udp)
	}
	if got := udp[uint64(os.Getpid())]; got < many || got > many+5 {
		t.Errorf("counted %d of %d ports; before that %v", got, many, before)
	}
	if share, _ := askPorts(); share < float64(many)/AllPorts || share > 1 {
		t.Error(share)
	}
}

func TestLayoutOfPortTables(t *testing.T) {
	row := portTables[0][1] // a connection over IPv6
	b := make([]byte, 4+2*row.row)
	binary.LittleEndian.PutUint32(b, 9) // more than there is room for
	for i, port := range []uint16{443, 50000} {
		binary.BigEndian.PutUint16(b[4+i*row.row+20:], port)
		binary.LittleEndian.PutUint32(b[4+i*row.row+52:], 77)
	}
	taken, by := map[uint16]bool{}, map[uint64]int{}
	row.count(b, taken, by)
	row.count(b, taken, by) // the same port again
	row.count(nil, taken, by)
	if len(taken) != 1 || by[77] != 1 {
		t.Errorf("%v %v", taken, by)
	}
}
