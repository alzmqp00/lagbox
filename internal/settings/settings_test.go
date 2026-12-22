package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "new")
	if got := Load(folder); got != (Settings{}) {
		t.Errorf("%+v", got)
	}
	want := Settings{Language: "en", TaskbarOnly: true, Minutes: 10}
	for range 2 { // the second time there is a file already
		if err := Save(folder, want); err != nil {
			t.Fatal(err)
		}
	}
	if got := Load(folder); got != want {
		t.Errorf("%+v", got)
	}
	if err := os.WriteFile(filepath.Join(folder, name), []byte(`{"language": 7`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(folder); got != (Settings{}) {
		t.Errorf("a damaged file: %+v", got)
	}
}

// Somebody chooses German in the terminal while the window is open.
func TestTwoAtOnce(t *testing.T) {
	folder := t.TempDir()
	window := Settings{Minutes: 60}
	if err := Save(folder, Settings{Minutes: 60, Language: "de"}); err != nil {
		t.Fatal(err)
	}
	window, err := Change(folder, window, func(s *Settings) { s.Quiet = true })
	if err != nil || window != (Settings{Minutes: 60, Language: "de", Quiet: true}) || Load(folder) != window {
		t.Errorf("%+v, %v", window, err)
	}
	if got, _ := Change(t.TempDir(), window, func(s *Settings) { s.Minutes = 10 }); got.Language != "de" || got.Minutes != 10 {
		t.Errorf("without a file: %+v", got)
	}
}
