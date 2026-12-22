package sample

import "slices"

// Compilers, installers and scripts start programs that live for less than a second. Most
// of them begin and end between two readings, so nobody sees them: the processor is busy,
// and the programs in the list do not explain it. But each reading finds a few that have
// just begun, and misses a few that were there the last time. Those tell who the others were.

// credit shares out processor time that no program in the list has used, in cores. All of
// it was used by programs that have ended since the last reading, because the others were
// asked. So it goes to the names that have come or gone, in proportion to how hard those
// that we did see were working. It returns the list with an entry for each of them.
func credit(before, all []process, missing float64) []process {
	if missing <= 0 {
		return all
	}
	brief := cameOrWent(before, all)
	sum := 0.0
	for _, p := range brief {
		sum += p.pace
	}
	all = slices.Clip(all)
	for _, p := range brief {
		all = append(all, process{id: p.id, parent: p.parent, born: p.born, name: p.name, cpu: missing * p.pace / sum, ended: true})
	}
	return all
}

// cameOrWent returns the programs that are only in one of the two readings, with their pace.
func cameOrWent(before, all []process) []process {
	type one struct {
		id   uint64
		born int64
	}
	there := make(map[one]bool, len(all))
	var out []process
	for _, p := range all {
		there[one{p.id, p.born}] = true
		if p.pace > 0 {
			out = append(out, p)
		}
	}
	for _, p := range before {
		if !there[one{p.id, p.born}] {
			p.pace = max(p.pace, p.cpu, leastPace)
			out = append(out, p)
		}
	}
	return out
}

// leastPace is for a program that has not had the time to show what it does.
const leastPace = 0.01

// pace is how many cores a program has used since it began, both in seconds. The clocks
// behind these numbers are coarse, so for very short times it can only be an estimate.
func pace(used, age float64, threads int) float64 {
	const tick = 1.0 / 64
	return max(min(used/max(age, tick), float64(threads)), leastPace)
}

// between lists programs that only pass on what somebody else has asked for.
var between = map[string]bool{
	"cmd": true, "PowerShell": true, "bash": true, "sh": true, "dash": true, "zsh": true, "fish": true, "busybox": true,
	"conhost": true, "OpenConsole": true, "winpty": true, "winpty-agent": true, "sudo": true, "env": true, "nohup": true, "timeout": true, "time": true, "xargs": true, "nice": true,
}

// terminals lists programs in which a person types commands. That person knows what was started.
var terminals = map[string]bool{
	"WindowsTerminal": true, "mintty": true, "alacritty": true, "wezterm-gui": true, "ConEmu64": true, "tmux: server": true, "screen": true, "sshd": true, "sshd-session": true, "login": true,
	"gnome-terminal-": true, "gnome-terminal": true, "ptyxis-agent": true, "konsole": true, "xterm": true, "kitty": true, "foot": true, "Terminal": true, "iTerm2": true, "ghostty": true,
	"init": true, "launchd": true, "containerd-shim": true, "Relay": true, "SessionLeader": true,
}

// starters tells for every process which program started it, or "" when that is unknown,
// the system, or a person with a terminal. Who reads that "Edge WebView" keeps the processor
// busy cannot do much with it, and wants to know that it belongs to Teams.
func starters(all []process) []string {
	at := make(map[uint64]int, len(all))
	for i, p := range all {
		at[p.id] = i
	}
	out := make([]string, len(all))
	for i := range all {
		p := all[i]
		for range 32 { // no family is that old, and numbers that form a circle do not keep us here
			j, ok := at[p.parent]
			if !ok || p.parent == 0 || all[j].born > p.born { // it has ended, and somebody younger has its number now
				break
			}
			p = all[j]
			if p.name == all[i].name || between[p.name] {
				continue
			}
			if !PartOfSystem(p.name) && !terminals[p.name] {
				out[i] = p.name
			}
			break
		}
	}
	return out
}

// origins fills in By. Several programs may use the same helper, so it only names one that
// is behind most of what the helper does with the processor and with memory.
func origins(all []process, programs map[string]*Program) {
	type pair struct{ name, by string }
	part := map[pair]float64{}
	share := func(x, of float64) float64 {
		if of <= 0 {
			return 0
		}
		return x / of
	}
	for i, by := range starters(all) {
		if p := all[i]; by != "" {
			m := programs[p.name]
			part[pair{p.name, by}] += share(p.cpu, m.CPU) + share(float64(p.memory), float64(m.Memory))
		}
	}
	for who, sum := range part {
		if sum > 1 { // of 2, so there is never more than one
			programs[who.name].By = who.by
		}
	}
}
