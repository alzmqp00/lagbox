package sample

import (
	"testing"
	"time"
)

// On a computer without memory the performance counters answered after half a minute.
func TestTheKernelDoesNotWaitForTheOthers(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	w := r.(*windowsReader)
	w.beside.close()
	slow := &beside{questions: make(chan question, 1), answers: make(chan answer, 1)}
	release := make(chan bool)
	go func() {
		for q := range slow.questions {
			<-release
			slow.answers <- answer{speed: 1, gpu: 0.5, gpuOf: make([]float64, len(q.all)), hung: []string{"x"}, deep: q.s.Deep}
		}
	}()
	w.beside = slow
	defer w.Close()
	read := func() (Snapshot, time.Duration) {
		start := time.Now()
		s, err := r.Read()
		if err != nil || s.MemTotal == 0 || s.CPU < 0 || len(s.Programs) == 0 || s.CommitLimit == 0 {
			t.Fatalf("%+v %v", s, err)
		}
		return s, time.Since(start)
	}
	time.Sleep(100 * time.Millisecond)
	if s, took := read(); took > patience+500*time.Millisecond || s.Speed != -1 || s.GPU != -1 || s.Hung != nil {
		t.Errorf("the first one took %v: %+v", took, s)
	}
	time.Sleep(100 * time.Millisecond)
	if _, took := read(); took > 500*time.Millisecond {
		t.Errorf("the second one waited %v again", took)
	}
	release <- true // the late answer, which is about another moment
	time.Sleep(100 * time.Millisecond)
	go func() { release <- true }()
	if s, _ := read(); s.Speed != 1 || len(s.Hung) != 1 {
		t.Errorf("it did not recover: %+v", s)
	}
}
