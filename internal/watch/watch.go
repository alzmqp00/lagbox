// Package watch measures all the time and keeps the record, for the window and for the
// live view in the terminal.
package watch

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/view"
)

const every = 5 * time.Second

// Who writes the record.
type Who int

const (
	Nobody    Who = iota // the folder cannot be written
	Here                 // this program
	Elsewhere            // another lagbox, which is just as good
)

// State is what is known at the moment.
type State struct {
	History view.History
	Last    sample.Snapshot
	Who     Who
	Trouble error // why nothing is recorded or measured at the moment
}

type Watcher struct {
	folder string
	news   func()
	clear  chan chan error
	stop   chan struct{}
	done   chan struct{}

	mu    sync.Mutex
	state State
}

// Start begins to measure. News is called from another goroutine whenever the state has
// changed.
func Start(folder string, news func()) *Watcher {
	w := &Watcher{folder: folder, news: news, clear: make(chan chan error), stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		w.run()
		close(w.done)
	}()
	return w
}

// See lets somebody look at the state while nothing changes it. It must be quick.
func (w *Watcher) See(look func(s *State)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	look(&w.state)
}

// Clear deletes the record and what is remembered of it. It fails when another lagbox is
// writing, because that one would go on.
func (w *Watcher) Clear() error {
	answer := make(chan error, 1)
	select {
	case w.clear <- answer:
		return <-answer
	case <-w.done:
	case <-time.After(3 * time.Second):
	}
	return errors.New("the record is not ready yet")
}

// Stop ends the recording and waits until everything is written.
func (w *Watcher) Stop() {
	close(w.stop)
	<-w.done
}

// recorded remembers who writes the record, and what went wrong.
func (w *Watcher) recorded(who Who, err error) {
	if err != nil {
		who = Nobody
	}
	if file := (*fs.PathError)(nil); errors.As(err, &file) { // the reason first, because there is not always room for all of it
		err = fmt.Errorf("%w (%s)", file.Err, file.Path)
	}
	w.See(func(s *State) { s.Who, s.Trouble = who, err })
}

func (w *Watcher) run() {
	var box *recorder.Writer
	open := func() {
		b, err := recorder.Open(w.folder)
		switch {
		case err == nil:
			// A full disk must not end the recording, it is a moment to remember.
			box = b.InBackground(func(err error) { w.recorded(Here, err) })
			w.recorded(Here, nil)
		case errors.Is(err, recorder.ErrRecording):
			w.recorded(Elsewhere, nil)
		default:
			w.recorded(Nobody, err)
		}
	}
	open()
	defer func() {
		if box != nil {
			box.Close()
		}
	}()
	record, _ := recorder.Between(w.folder, time.Now().Add(-view.Kept), time.Now())
	w.See(func(s *State) {
		s.History.Load(record)
	})
	record = nil
	w.news()

	sample.StayInMemory()
	r, err := sample.Open()
	if err != nil {
		w.recorded(Nobody, err)
		w.news()
		return
	}
	defer r.Close()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for i := 1; ; i++ {
		select {
		case <-w.stop:
			return
		case answer := <-w.clear:
			err := recorder.ErrRecording
			if box != nil {
				err = box.Clear()
			}
			if err == nil {
				w.See(func(s *State) { s.History = view.History{} })
			}
			answer <- err
			continue
		case <-tick.C:
		}
		snapshot, err := r.Read()
		if err != nil {
			continue
		}
		if box != nil {
			box.Add(snapshot)
		} else if i%12 == 0 {
			open()
		}
		w.See(func(s *State) {
			s.History.Add(snapshot)
			if i%4 == 0 {
				s.History.Examine()
			}
			s.Last = snapshot
		})
		w.news()
	}
}
