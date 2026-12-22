//go:build windows

package window

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alzmqp00/lagbox/internal/speak"
)

// Everything that the window says needs a translation. Whether the other languages have
// the same words as Chinese is checked in the package speak.
func TestTheWindowIsTranslated(t *testing.T) {
	chinese, err := speak.Choose("zh-TW")
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, pattern := range []string{"*.go", "../view/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) < 2 {
			t.Fatal(files, err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			code.Write(b)
		}
	}
	found := map[string]bool{}
	check := func(english string) {
		if found[english] = true; chinese.Words(english) == english {
			t.Errorf("no translation for %q", english)
		}
	}
	for _, m := range regexp.MustCompile("(?:a\\.tr|t\\.Words)\\((\"(?:[^\"\\\\]|\\\\.)*\")\\)").FindAllStringSubmatch(code.String(), -1) {
		var english string
		if _, err := fmt.Sscanf(m[1], "%q", &english); err != nil {
			t.Fatal(m[1], err)
		}
		check(english)
	}
	for _, pattern := range []string{`\{"([A-Z][^"]*)", \d+, (?:true|false)\}`, `\tadd\([^"]*"([^"]*)"`, `(?:Fine|Slight|Noticeable|Severe): "([A-Z]\w+)"`} {
		all := regexp.MustCompile(pattern).FindAllStringSubmatch(code.String(), -1)
		if len(all) < 4 {
			t.Errorf("%s finds only %d texts", pattern, len(all))
		}
		for _, m := range all {
			check(m[1])
		}
	}
	for _, name := range lanes {
		check(name)
	}
	if len(found) < 90 {
		t.Errorf("found only %d texts", len(found))
	}
}
