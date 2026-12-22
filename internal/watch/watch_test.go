package watch

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alzmqp00/lagbox/internal/recorder"
)

func TestWatching(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "lagbox")
	told := make(chan bool, 100)
	w := Start(folder, func() { told <- true })
	wait := func(what string) {
		select {
		case <-told:
		case <-time.After(20 * time.Second):
			t.Fatal("nothing is told about", what)
		}
	}
	wait("the record")
	w.See(func(s *State) {
		if s.Who != Here || len(s.History.Points) != 0 {
			t.Errorf("%+v", s)
		}
	})
	wait("the first snapshot")
	w.See(func(s *State) {
		if len(s.History.Points) != 1 || s.Last.MemTotal == 0 {
			t.Errorf("%+v", s)
		}
	})

	second := Start(folder, func() {}) // another one looks on, but does not write
	time.Sleep(300 * time.Millisecond)
	second.See(func(s *State) {
		if s.Who != Elsewhere {
			t.Errorf("two are writing: %+v", s)
		}
	})
	if err := second.Clear(); err == nil {
		t.Error("deleted a record that somebody else is writing")
	}
	second.Stop()

	if err := w.Clear(); err != nil {
		t.Error(err)
	}
	w.See(func(s *State) {
		if len(s.History.Points) != 0 {
			t.Error("still remembers what was deleted")
		}
	})
	wait("the next snapshot")
	w.Stop()
	if got, err := recorder.Between(folder, time.Now().Add(-time.Hour), time.Now()); err != nil || len(got) != 1 {
		t.Errorf("%d snapshots, %v", len(got), err)
	}
}

func TestAFolderThatCannotBeWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	told := make(chan bool, 10)
	w := Start(filepath.Join(file, "lagbox"), func() { told <- true })
	<-told
	w.See(func(s *State) {
		if s.Who != Nobody || s.Trouble == nil {
			t.Errorf("%+v", s)
		}
	})
	w.Stop()
}
