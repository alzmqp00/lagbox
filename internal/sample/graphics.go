package sample

import (
	"fmt"
	"strings"
)

// graphics takes the use of every engine of the graphics card by every process,
// in percent, as Windows counts it under names like
//
//	pid_1234_luid_0x00000000_0x0000C85A_phys_0_eng_0_engtype_3D
//
// A card draws, copies and decodes video with separate engines. One that is full
// holds things up even when the others are idle, so the busiest one counts. The
// processes get their part of it.
func graphics(use map[string]float64, all []process) float64 {
	engines := map[string]map[uint64]float64{}
	totals := map[string]float64{}
	busiest := ""
	for name, percent := range use {
		var id uint64
		rest, ok := strings.CutPrefix(name, "pid_")
		number, engine, found := strings.Cut(rest, "_")
		if _, err := fmt.Sscan(number, &id); !ok || !found || err != nil {
			continue
		}
		if engines[engine] == nil {
			engines[engine] = map[uint64]float64{}
		}
		engines[engine][id] += percent / 100
		totals[engine] += percent / 100
	}
	for engine, total := range totals {
		if busiest == "" || total > totals[busiest] {
			busiest = engine
		}
	}
	for i := range all {
		all[i].gpu = engines[busiest][all[i].id]
	}
	return min(totals[busiest], 1)
}
