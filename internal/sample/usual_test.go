package sample

import (
	"testing"
	"time"
)

func TestUsual(t *testing.T) {
	var u Usual
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	see := func(after time.Duration, cpu, speed, fetch, busy, write float64) Snapshot {
		s := Snapshot{Time: at.Add(after), CPU: cpu, Speed: speed, DiskBusy: busy, DiskWrite: write, Deep: Deep{Fetch: fetch, Power: &Power{}}}
		u.Learn(s)
		u.Fill(&s)
		return s
	}
	see(0, 0.03, 0.4, 40, 0, 0) // a resting computer teaches nothing
	see(time.Minute, 0.95, 1.6, 70, 0.95, 2e9)
	s := see(2*time.Minute, 0.95, 1.1, 210, 0.95, 1e8)
	if s.UsualFetch != 70 || s.Power.Best != 1.6 || s.BestWrite != 2e9 {
		t.Errorf("%+v %+v", s.Deep, s.Power)
	}
	if s = see(13*time.Minute, 0.95, 1.0, 200, 0.95, 5e7); s.Power.Best != 1.0 || s.BestWrite != 5e7 {
		t.Errorf("remembers too long: %+v %+v", s.Deep, s.Power)
	}
	var late Usual
	jam := Snapshot{Time: at, CPU: 0.6, Deep: Deep{Fetch: 290}}
	late.Learn(jam)
	if late.Fill(&jam); jam.UsualFetch != 0 {
		t.Errorf("learned from a jam that a jam is usual: %+v", jam.Deep)
	}
	for range enough {
		late.Learn(jam)
	}
	if late.Fill(&jam); jam.UsualFetch != 290 {
		t.Errorf("does not get to know a computer with slow memory: %+v", jam.Deep)
	}
	if len(u.speeds) > 3 || len(u.writes) > 3 {
		t.Errorf("keeps too much: %v %v", u.speeds, u.writes)
	}
}
