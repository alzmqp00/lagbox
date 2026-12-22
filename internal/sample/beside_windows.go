package sample

import (
	"slices"
	"time"
)

// beside asks everything that somebody else has to answer: the performance counters,
// the windows on the screen, the disks about themselves, the graphics card. When memory
// has run out, any of them may take half a minute, because the one who answers has been
// moved to the disk. The measurements that only need the kernel must not wait for that:
// it is the moment that people want to know about.
type beside struct {
	loading   chan *counters
	counters  *counters // nil until they are loaded
	deep      deepState
	questions chan question
	answers   chan answer
	late      bool // the last question has not been answered yet
}

// patience is how long one snapshot waits for the answers. Usually they take 5 ms.
const patience = time.Second

type question struct {
	s       Snapshot // what is known so far
	all     []process
	busiest int // the number of the busiest disk, or -1
	disks   map[int]diskCounters
}

type answer struct {
	speed, gpu float64
	gpuOf      []float64 // for every process of the question
	hung       []string
	ports      map[uint64]int // that each process holds, only while they are getting scarce
	deep       Deep
	interrupts float64 // cores
}

func askBeside() *beside {
	b := &beside{loading: make(chan *counters, 1), questions: make(chan question, 1), answers: make(chan answer, 1)}
	go func() { b.loading <- loadCounters() }()
	b.deep.start()
	go func() {
		for q := range b.questions {
			b.answers <- b.look(q)
		}
		if b.counters == nil {
			b.counters = <-b.loading
		}
		b.counters.close()
	}()
	return b
}

// ask returns the answers, or false when they do not come in time. Then the snapshot has
// to do without them, and so does every one after it until the late answer has arrived.
func (b *beside) ask(q question) (answer, bool) {
	if b.late {
		select {
		case <-b.answers: // it was about another moment
			b.late = false
		default:
			return answer{}, false
		}
	}
	q.all = slices.Clone(q.all) // this one is still used on both sides
	b.questions <- q
	timeout := time.NewTimer(patience)
	defer timeout.Stop()
	select {
	case a := <-b.answers:
		return a, true
	case <-timeout.C:
		b.late = true
		return answer{}, false
	}
}

func (b *beside) close() { close(b.questions) }

func (b *beside) look(q question) answer {
	a := answer{speed: -1, gpu: -1}
	if b.counters == nil {
		select {
		case b.counters = <-b.loading:
		default:
		}
	}
	var use map[string]float64 // of the graphics engines
	if b.counters != nil {
		done := timed("counters")
		b.counters.collect()
		a.speed = first(b.counters.values("speed"), 100)
		if use = b.counters.values("gpu"); use != nil {
			a.gpu = graphics(use, q.all)
			for _, p := range q.all {
				a.gpuOf = append(a.gpuOf, p.gpu)
			}
		}
		done()
	}
	done := timed("windows")
	for _, id := range hung() {
		for _, p := range q.all {
			if p.id == id && !slices.Contains(a.hung, p.name) {
				a.hung = append(a.hung, p.name)
			}
		}
	}
	done()
	done = timed("devices")
	b.deep.fill(&q.s, q.busiest, q.disks, b.counters, use)
	done()
	a.deep, a.interrupts = q.s.Deep, b.deep.interrupts
	const scarce = 0.5
	if share, held := askPorts(); share > 0 {
		if a.deep.Ports = share; share >= scarce {
			a.ports = held
		}
	}
	return a
}

// Parts is told how long each part of a snapshot took. It is only there to find out what
// is slow, and nil otherwise.
var Parts func(name string, took time.Duration)

func timed(name string) (done func()) {
	if Parts == nil {
		return func() {}
	}
	start := clock()
	return func() { Parts(name, clock()-start) }
}
