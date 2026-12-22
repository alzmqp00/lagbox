//go:build linux

// Command init is the first program of a very small virtual machine. It causes
// slowdowns that nobody should cause on a real computer, such as a full memory,
// and lets lagbox guess. lagbox is not told what is going on, and it runs as an
// ordinary user.
package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const user = 1000

func main() {
	defer syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	must(syscall.Mount("dev", "/dev", "devtmpfs", 0, ""))
	screen, err := os.OpenFile("/dev/ttyS0", os.O_WRONLY, 0)
	must(err)
	os.Stdout, os.Stderr = screen, screen
	must(syscall.Mount("proc", "/proc", "proc", 0, ""))
	must(syscall.Mount("sys", "/sys", "sysfs", 0, ""))
	modules, _ := filepath.Glob("/modules/*")
	slices.Sort(modules)
	for _, m := range modules {
		must(load(m))
	}
	must(syscall.Mount("/dev/vda", "/tmp", "ext4", 0, ""))
	must(os.Chmod("/tmp", 0o777))
	if name, err := syscall.BytePtrFromString("/dev/vdb"); err == nil { // fails when the machine has no swap
		syscall.Syscall(syscall.SYS_SWAPON, uintptr(unsafe.Pointer(name)), 0, 0)
	}

	// Programs that lie on a disk can be thrown out of memory and read again, which
	// is what happens to them on a real computer that runs out of memory.
	must(os.MkdirAll("/tmp/bin", 0o755))
	for _, name := range []string{"lagbox", "induce", "raw"} {
		b, err := os.ReadFile("/" + name)
		must(err)
		must(os.WriteFile("/tmp/bin/"+name, b, 0o755))
		must(os.Remove("/" + name))
	}
	syscall.Sync()

	words := os.Args[1:]
	if len(words) > 0 && strings.Contains(words[len(words)-1], ":") {
		for _, load := range words {
			measure(load)
		}
		return
	}
	show := slices.Contains(words, "show")
	causes := slices.DeleteFunc(words, func(w string) bool { return w == "show" })
	rand.Shuffle(len(causes), func(i, j int) { causes[i], causes[j] = causes[j], causes[i] })
	right := 0
	for _, cause := range causes {
		if try(cause, show) {
			right++
		}
	}
	fmt.Printf("%d of %d right\n", right, len(causes))
	time.Sleep(200 * time.Millisecond) // let the last line reach the screen
}

// measure prints what the system reports under a load such as cpu:8 (threads),
// disk:4 (writers) or memory:120 (percent of the memory), to choose limits.
func measure(load string) {
	cause, amount, ok := strings.Cut(load, ":")
	if !ok {
		return
	}
	args := []string{"-cause", cause, "-seconds", "60"}
	switch cause {
	case "memory":
		percent, _ := strconv.Atoi(amount)
		args = append(args, "-megabytes", strconv.Itoa(memory()*percent/100))
	default:
		args = append(args, "-threads", amount, "-megabytes", "128")
	}
	c := command("/induce", args...)
	must(c.Start())
	time.Sleep(4 * time.Second)
	out, _ := command("/raw", "-mean", "-seconds", "4").Output()
	fmt.Printf("%-11s %s", load, out)
	c.Process.Kill()
	c.Wait()
	time.Sleep(2 * time.Second)
}

func try(cause string, show bool) bool {
	half := runtime.NumCPU() / 2
	want := map[string]string{
		"cpu": "program induce", "onecore": "one-core induce", "disk": "disk induce", "memory": "memory induce", "none": "none ", "half": "none ",
	}[cause]
	if cause == "half" && half == 1 {
		want = "one-core induce"
	}
	stop := start(cause)
	time.Sleep(4 * time.Second)
	var raw strings.Builder // what the system reports in the same seconds
	watching := command("/raw", "-seconds", "4")
	watching.Stdout = &raw
	if show {
		must(watching.Start())
	}
	began := time.Now()
	out, err := command("/lagbox", "-json", "-seconds", "4").Output()
	took := time.Since(began)
	if show {
		watching.Wait()
		defer func() { fmt.Print(raw.String()) }()
	}
	stop()
	var verdicts []struct {
		Cause, Culprit, Headline, Because string
		Mild                              bool
		Facts                             []struct{ Name, Value string }
	}
	if err != nil || json.Unmarshal(out, &verdicts) != nil || len(verdicts) == 0 {
		fmt.Printf("%-6s %-8s -> no answer: %v\n", "WRONG", cause, err)
		return false
	}
	v := verdicts[0]
	got, mark := v.Cause+" "+v.Culprit, "WRONG"
	if v.Mild {
		got += " (mild)"
	}
	// A full processor or a busy disk may be mild, depending on the machine. A
	// memory that spills onto the disk is not.
	_, swap := left()
	good := got == want || (cause == "cpu" || cause == "disk" || cause == "memory" && swap == 0) && got == want+" (mild)"
	if good {
		mark = "ok"
	}
	var facts []string
	for _, f := range v.Facts {
		facts = append(facts, f.Name+" "+f.Value)
	}
	fmt.Printf("%-6s %-8s -> %-22s in %4.1f s  %s\n", mark, cause, got, took.Seconds(), strings.Join(facts, ", "))
	if show {
		fmt.Printf("       %s %s\n", v.Headline, v.Because)
	}
	time.Sleep(3 * time.Second) // the machine has to calm down before the next one
	return good
}

// start begins a slowdown and returns a way to end it.
func start(cause string) func() {
	args := []string{"-cause", cause, "-seconds", "60"}
	switch cause {
	case "none":
		return func() {}
	case "half":
		args[1] = "cpu"
		args = append(args, "-threads", strconv.Itoa(runtime.NumCPU()/2))
	case "disk":
		args = append(args, "-megabytes", "128")
	case "memory":
		size := memory() * 5 / 4 // more than there is, so that it has to move to the swap disk
		if free, swap := left(); swap == 0 {
			size = free - 14 // without swap the system would end the program that takes too much
		}
		args = append(args, "-megabytes", strconv.Itoa(size))
	}
	c := command("/induce", args...)
	must(c.Start())
	return func() {
		c.Process.Kill()
		c.Wait()
	}
}

// command runs a program as an ordinary user.
func command(name string, args ...string) *exec.Cmd {
	c := exec.Command("/tmp/bin"+name, args...)
	c.Dir = "/tmp"
	c.Env = []string{"HOME=/tmp", "TMPDIR=/tmp"}
	c.Stderr = os.Stderr
	c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: user, Gid: user}}
	return c
}

// left returns the memory that is free and the size of the swap space, in MB.
func left() (free, swap int) {
	var info syscall.Sysinfo_t
	must(syscall.Sysinfo(&info))
	return int(info.Freeram * uint64(info.Unit) >> 20), int(info.Totalswap * uint64(info.Unit) >> 20)
}

// memory is the size of the memory in MB.
func memory() int {
	var info syscall.Sysinfo_t
	must(syscall.Sysinfo(&info))
	return int(info.Totalram * uint64(info.Unit) >> 20)
}

func load(module string) error {
	f, err := os.Open(module)
	if err != nil {
		return err
	}
	defer f.Close()
	const finitModule = 313 // on amd64
	none, _ := syscall.BytePtrFromString("")
	if _, _, errno := syscall.Syscall(finitModule, f.Fd(), uintptr(unsafe.Pointer(none)), 0); errno != 0 && errno != syscall.EEXIST {
		return fmt.Errorf("%s: %w", module, errno)
	}
	return nil
}

func must(err error) {
	if err != nil {
		fmt.Println("init:", err)
		time.Sleep(200 * time.Millisecond)
		syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	}
}
