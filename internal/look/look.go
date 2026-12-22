// Package look examines the computer once. The terminal and the window both use it.
package look

import (
	"time"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
)

// Now watches the computer for some seconds and explains what it sees, together with
// the last measurement. A record in the folder helps to know what is usual.
func Now(folder string, seconds int) ([]diagnose.Verdict, sample.Snapshot, error) {
	r, err := sample.Open()
	if err != nil {
		return nil, sample.Snapshot{}, err
	}
	defer r.Close()
	past, _ := recorder.Between(folder, time.Now().Add(-time.Hour), time.Now()) // without a record there is just less to compare with
	// Starting takes a good part of one core for a moment. On a small computer that is
	// enough to change the answer, so the first look is thrown away.
	time.Sleep(sample.WarmUp)
	if _, err := r.Read(); err != nil {
		return nil, sample.Snapshot{}, err
	}
	var seen []sample.Snapshot
	for range max(seconds, 1) {
		time.Sleep(time.Second)
		s, err := r.Read()
		if err != nil {
			return nil, sample.Snapshot{}, err
		}
		seen = append(seen, s)
	}
	diagnose.Remember(past, seen)
	return diagnose.Explain(seen, sample.System), seen[len(seen)-1], nil
}
