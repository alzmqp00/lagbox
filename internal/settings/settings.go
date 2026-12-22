// Package settings remembers the few choices that a person can make.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Settings are kept in a small file next to the record.
type Settings struct {
	Language    string `json:"language,omitempty"`    // such as "de"; empty is the language of the system
	Look        string `json:"look,omitempty"`        // "light" or "dark"; empty is like Windows
	TaskbarOnly bool   `json:"taskbarOnly,omitempty"` // a minimised window stays in the taskbar
	Minutes     int    `json:"minutes,omitempty"`     // how much of the past the window shows; 0 lets it choose
	KnowsTray   bool   `json:"knowsTray,omitempty"`   // has been told once where a minimised window goes
	Quiet       bool   `json:"quiet,omitempty"`       // does not want a message after a severe slowdown
}

const name = "settings.json"

// Load returns the choices, or the usual ones when there is no file or a damaged one.
func Load(folder string) Settings {
	var s Settings
	b, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil || json.Unmarshal(b, &s) != nil {
		return Settings{}
	}
	return s
}

// Change makes one choice and saves it. The rest is read again before, because another
// lagbox may have made a choice meanwhile. Known is what holds when there is no file.
func Change(folder string, known Settings, choice func(s *Settings)) (Settings, error) {
	if b, err := os.ReadFile(filepath.Join(folder, name)); err == nil {
		var s Settings
		if json.Unmarshal(b, &s) == nil {
			known = s
		}
	}
	choice(&known)
	return known, Save(folder, known)
}

// Save writes a new file before it replaces the old one, so that a full disk cannot
// leave half a file.
func Save(folder string, s Settings) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	fresh := filepath.Join(folder, name+".new")
	if err := os.WriteFile(fresh, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(fresh, filepath.Join(folder, name))
}
