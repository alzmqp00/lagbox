package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/alzmqp00/lagbox/internal/resource"
)

// The linker puts the .syso files into the program as they are. Making them
// again shows that they hold what the source says and nothing else.
func TestResourcesAreFromTheSource(t *testing.T) {
	manifest, err := os.ReadFile("../resource/lagbox.manifest")
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range resource.Arches {
		want, err := resource.Object(arch, manifest)
		if err != nil {
			t.Fatal(err)
		}
		have, err := os.ReadFile(resource.FileName(arch))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(have, want) {
			t.Errorf("%s is out of date: run `go run ./cmd/resource`", resource.FileName(arch))
		}
	}
}
