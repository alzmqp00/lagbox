package sample

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// TestCountingPorts lets another process take the ports. In this one the network library must
// not be loaded, which is what TestDeepValuesOfThisComputer looks at.
func TestCountingPorts(t *testing.T) {
	const variable, many = "LAGBOX_TEST_PORTS", 300
	if os.Getenv(variable) != "" {
		// Package net would load the network library already when it is linked in.
		var data syscall.WSAData
		syscall.WSAStartup(0x202, &data)
		for range many {
			h, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
			if err != nil || syscall.Bind(h, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}) != nil {
				os.Exit(1)
			}
		}
		fmt.Println("ready")
		io.Copy(io.Discard, os.Stdin) // until the other side has counted
		return
	}
	c := exec.Command(os.Args[0], "-test.run", "^TestCountingPorts$")
	c.Env = append(os.Environ(), variable+"=1")
	in, _ := c.StdinPipe()
	out, _ := c.StdoutPipe()
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	defer in.Close()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatal(line, err)
	}
	taken, held := map[uint16]bool{}, map[uint64]int{}
	for _, table := range portTables[1] {
		table.count(table.read(), taken, held)
	}
	if got := held[uint64(c.Process.Pid)]; got != many {
		t.Errorf("counted %d of %d ports", got, many)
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
