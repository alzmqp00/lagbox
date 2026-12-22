//go:build linux

// Command init is the first program of a very small virtual machine. It causes
// slowdowns that nobody should cause on a real computer, such as a full memory,
// and lets lagbox guess. lagbox is not told what is going on, and it runs as an
// ordinary user.
package main

import (
	"encoding/json"
	"errors"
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
		if name == "induce" { // the same under another name, for tests with two programs
			must(os.WriteFile("/tmp/bin/noise", b, 0o755))
		}
		must(os.Remove("/" + name))
	}
	syscall.Sync()

	words := os.Args[1:]
	if len(words) > 0 && words[0] == "demo" {
		demo()
		return
	}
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
	if right == len(causes) {
		fmt.Println("all right")
	}
	time.Sleep(200 * time.Millisecond) // let the last line reach the screen
}

// demo is the scene of the recording in the README: a build on a small server takes
// all of the memory. Every line starts with the time at which it appeared.
func demo() {
	began := time.Now()
	record := command("/lagbox", "record")
	must(record.Start())
	time.Sleep(20 * time.Second)
	build := exec.Command("/tmp/node", "--max-old-space-size=3000", "/tmp/build.js")
	build.Env = []string{"HOME=/tmp"}
	build.Stderr = os.Stderr
	build.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: user, Gid: user}}
	must(build.Start())
	time.Sleep(25 * time.Second)
	say := func(args ...string) {
		fmt.Printf("@ %.1f $ lagbox %s\n", time.Since(began).Seconds(), strings.Join(args, " "))
		out, err := command("/lagbox", args...).Output()
		fmt.Printf("@ %.1f\n%s", time.Since(began).Seconds(), out)
		if err != nil {
			fmt.Println("@ error", err)
		}
	}
	say()
	time.Sleep(15 * time.Second)
	fmt.Println("@ build is still running:", build.Process.Signal(syscall.Signal(0)) == nil)
	build.Process.Kill()
	build.Wait()
	time.Sleep(20 * time.Second)
	say()
	say("back", "10m")
	record.Process.Kill()
	record.Wait()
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

// A test is something that makes the computer slow, and what lagbox has to say about it.
type test struct {
	loads [][]string // arguments of induce, or of its copy called noise
	first string     // cause and culprit of the first verdict
	also  string     // of another one
	mild  bool       // the answer may be that others hardly have to wait
}

func tests() map[string]test {
	half := runtime.NumCPU() / 2
	size := memory() * 5 / 4 // more than there is, so that it has to move to the swap disk
	free, swap := left()
	if swap == 0 {
		size = free - 14 // without swap the system would end the program that takes too much
	}
	disk := []string{"induce", "-cause", "disk", "-megabytes", "128"}
	full := []string{"induce", "-cause", "memory", "-megabytes", strconv.Itoa(size)}
	noise := []string{"noise", "-cause", "cpu"}
	all := map[string]test{
		"none":    {first: "none "},
		"cpu":     {loads: [][]string{{"induce", "-cause", "cpu"}}, first: "program induce", mild: true},
		"onecore": {loads: [][]string{{"induce", "-cause", "onecore"}}, first: "one-core induce"},
		"half":    {loads: [][]string{{"induce", "-cause", "cpu", "-threads", strconv.Itoa(half)}}, first: "none "},
		"disk":    {loads: [][]string{disk}, first: "disk induce", mild: true},
		"memory":  {loads: [][]string{full}, first: "memory induce", mild: swap == 0},
		// Two at once: the worst comes first, and the other one must not be missing.
		"cpu+disk":   {loads: [][]string{noise, disk}, also: "program noise+disk induce", mild: true},
		"cpu+memory": {loads: [][]string{noise, full}, first: "memory induce", also: "program noise", mild: swap == 0},
		// Far more data goes through a pipe or comes from the cache than the disk moves.
		"disk+pipe":  {loads: [][]string{{"noise", "-cause", "pipe"}, disk}, also: "disk induce", mild: true},
		"disk+cache": {loads: [][]string{{"noise", "-cause", "cache"}, disk}, also: "disk induce", mild: true},
	}
	if half == 1 {
		t := all["half"]
		t.first = "one-core induce"
		all["half"] = t
	}
	return all
}

func try(name string, show bool) bool {
	t, ok := tests()[name]
	if !ok {
		fmt.Println("there is no test called", name)
		return false
	}
	var running []*exec.Cmd
	for _, load := range t.loads {
		c := command("/"+load[0], append(load[1:], "-seconds", "60")...)
		must(c.Start())
		running = append(running, c)
	}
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
	for _, c := range running {
		c.Process.Kill()
		c.Wait()
	}
	var answer struct {
		Verdicts []struct {
			Cause, Culprit, Headline, Because string
			Mild                              bool
			Facts                             []struct{ Name, Value string }
		}
	}
	err = errors.Join(err, json.Unmarshal(out, &answer))
	verdicts := answer.Verdicts
	if err != nil || len(verdicts) == 0 {
		fmt.Printf("%-6s %-10s -> no answer: %v\n", "WRONG", name, err)
		return false
	}
	var got []string
	for i, v := range verdicts {
		words := v.Cause + " " + v.Culprit
		if v.Mild && !t.mild && i == 0 { // how bad the second one is may be a matter of opinion
			words += " (only mild)"
		}
		got = append(got, words)
	}
	good := t.first == "" || got[0] == t.first
	for _, other := range strings.Split(t.also, "+") {
		good = good && (other == "" || slices.Contains(got, other))
	}
	mark := "WRONG"
	if good {
		mark = "ok"
	}
	var facts []string
	for _, f := range verdicts[0].Facts {
		facts = append(facts, f.Name+" "+f.Value)
	}
	fmt.Printf("%-6s %-10s -> %-34s in %4.1f s  %s\n", mark, name, strings.Join(got, ", "), took.Seconds(), strings.Join(facts, ", "))
	if show {
		fmt.Printf("       %s %s\n", verdicts[0].Headline, verdicts[0].Because)
	}
	time.Sleep(3 * time.Second) // the machine has to calm down before the next one
	return good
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
