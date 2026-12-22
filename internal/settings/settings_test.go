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
