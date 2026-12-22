package sample

import (
	"encoding/binary"
	"testing"
)

func TestParseMacRusage(t *testing.T) {
	b := make([]byte, macRusageSize)
	for offset, v := range map[int]uint64{16: 1, 24: 2, 48: 4, 72: 5, 80: 6, 144: 7, 152: 8} {
		binary.LittleEndian.PutUint64(b[offset:], v)
	}
	got, ok := parseMacRusage(b)
	if want := (macUsage{ticks: 3, pageIns: 4, memory: 5, started: 6, read: 7, written: 8}); !ok || got != want {
		t.Errorf("got %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := parseMacRusage(b[:100]); ok {
		t.Error("accepted a short buffer")
	}
}

func TestParseMacProcess(t *testing.T) {
	b := make([]byte, macBSDInfoSize)
	b[16], b[17] = 0x34, 0x12
	copy(b[48:], "Google Chrome He")
	if got := parseMacProcess(b); got != (macProcess{"Google Chrome He", 0x1234}) {
		t.Errorf("comm only: %+v", got)
	}
	copy(b[64:], "Google Chrome Helper (Renderer)")
	if got := parseMacProcess(b); got != (macProcess{"Google Chrome Helper (Renderer)", 0x1234}) {
		t.Errorf("name: %+v", got)
	}
	if got := parseMacProcess(b[:50]); got != (macProcess{}) {
		t.Errorf("short buffer: %+v", got)
	}
}

func TestMacName(t *testing.T) {
	for in, want := range map[string]string{
		"Google Chrome Helper (Renderer)": "Google Chrome",
		"Microsoft Edge Helper (Renderer": "Microsoft Edge",
		"Code Helper (GPU)":               "VS Code",
		"mdworker_shared":                 "macOS Spotlight",
		"bad\x1bname":                     "badname",
	} {
		if got := macName(in); got != want {
			t.Errorf("macName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseMacNumber(t *testing.T) {
	// 16 GiB, with the final zero byte that syscall.Sysctl drops.
	if got, ok := parseMacNumber("\x00\x00\x00\x00\x04\x00\x00", 8); !ok || got != 16<<30 {
		t.Errorf("got %d, %v", got, ok)
	}
	if got, ok := parseMacNumber("\x2a\x00\x00\x00", 4); !ok || got != 42 {
		t.Errorf("got %d, %v", got, ok)
	}
	if _, ok := parseMacNumber("\x01\x00", 8); ok {
		t.Error("accepted a wrong size")
	}
}

func TestMacSwap(t *testing.T) {
	b := make([]byte, macSwapSize)
	binary.LittleEndian.PutUint64(b[0:], 4<<30)
	binary.LittleEndian.PutUint64(b[16:], 3<<30)
	total, used, ok := parseMacSwap(string(b[:macSwapSize-1]))
	if !ok || total != 4<<30 || used != 3<<30 {
		t.Fatalf("got %d, %d, %v", total, used, ok)
	}
	if got := macCommit(16<<30, 4<<30, total, used); got != 0.75 {
		t.Errorf("commit %v, want 0.75", got)
	}
	if got := macCommit(16<<30, 1<<30, 0, 0); got != -1 {
		t.Errorf("commit without swap %v, want -1", got)
	}
	if got := macCommit(0, 0, 0, 0); got != -1 {
		t.Errorf("commit without memory %v, want -1", got)
	}
}
