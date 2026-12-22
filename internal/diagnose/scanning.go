package diagnose

import (
	"fmt"

	"github.com/alzmqp00/lagbox/internal/sample"
)

// Scanning means that the antivirus checks files, and that programs wait for it.
//
// A program that opens a file for the first time has to wait until the antivirus has looked
// at it. Measured with Windows Defender: reading a new file of 6 KB took 1.2 to 1.8 ms the
// first time, and 0.04 ms after that. Copying 14,000 small files kept 7 to 11 of 16 cores
// busy with checks, while the program that copied them needed less than one. So half of the
// computer looks idle, nothing is overloaded, and copying or installing is slow all the same.
const Scanning Cause = "antivirus"

const (
	manyChecks   = 0.9  // cores. Checks that take this long are on the way of whoever opens the files
	mostlyChecks = 0.25 // of the processor
	manyRequests = 2000 // per second. Programs that work with many small files made 9,000 to 67,000; a browser reached 4,700 for a moment
)

func scanning(m sample.Snapshot, system string) *Verdict {
	guard := most(m.Programs, func(p sample.Program) float64 {
		if !sample.Antivirus(p.Name) {
			return 0
		}
		return p.CPU
	})
	if guard == nil || guard.CPU < manyChecks {
		return nil
	}
	if busy, _ := load(m); busy >= busyCPU && guard.CPU > mostOfIt*busy*float64(m.Cores) {
		return nil // the rule for the processor says it
	}
	v := &Verdict{
		Cause:    Scanning,
		Culprit:  guard.Name,
		Mild:     guard.CPU < mostlyChecks*float64(m.Cores),
		Headline: fmt.Sprintf("%s is checking files.", guard.Name),
		Because:  fmt.Sprintf("The checks keep %s of %d cores busy, and a program that opens a file has to wait until its check is complete.", cores(guard.CPU), m.Cores),
		Advice:   afterTheChecks(guard, nil),
		Weight:   weighScan,
		Facts:    []Fact{{guard.Name, fmt.Sprintf("%.1f of %d cores", guard.CPU, m.Cores), ""}},
	}
	who := whoseFiles(m)
	if v.Mild {
		v.Weight = weighMildScan
		// Another program that is stuck on a single core matters more than a few checks.
		if one := oneCore(m, system); one != nil && !sample.Antivirus(one.Culprit) && (who == nil || who.Name != one.Culprit) {
			v.Weight = weighFewChecks
		}
	}
	if who != nil {
		v.Headline = fmt.Sprintf("%s is checking the files that %s uses.", guard.Name, who.Name)
		v.Advice = afterTheChecks(guard, who)
		v.Facts = append(v.Facts, Fact{who.Name, fmt.Sprintf("%.0f file requests per second", who.Requests), ""})
	}
	if v.Mild {
		v.Headline = "Your computer is working normally, but " + v.Headline
	}
	if busy, words := load(m); busy >= 0 {
		v.Facts = append(v.Facts, Fact{"processor load", words, "under 85%"})
	}
	return v
}

// whoseFiles returns the program that keeps an antivirus busy, or nil when nobody stands out.
func whoseFiles(m sample.Snapshot) *sample.Program {
	asks := func(p sample.Program) float64 {
		if sample.Antivirus(p.Name) || p.Name == "Windows itself" || p.Name == "lagbox" {
			return 0
		}
		return p.Requests
	}
	first := most(m.Programs, asks)
	if first == nil || first.Requests < manyRequests {
		return nil
	}
	for _, p := range m.Programs {
		if p.Name != first.Name && asks(p) > first.Requests/2 {
			return nil
		}
	}
	return first
}

func afterTheChecks(guard, who *sample.Program) string {
	if who == nil {
		return "Let it finish. If this often happens at a bad time, choose another time for its scheduled scans."
	}
	advice := fmt.Sprintf("Let %s finish, and the checks end as well.", who.Name)
	if guard.Name == "Windows antivirus" {
		// https://learn.microsoft.com/defender-endpoint/microsoft-defender-endpoint-antivirus-performance-mode
		advice += " If you often work with many small files, such as source code, keep them on a Dev Drive of Windows 11, where programs hardly wait for the checks."
	}
	return advice
}
