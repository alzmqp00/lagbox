// Command resource writes the object files that give lagbox.exe its icon,
// manifest and version information. Run it from the top of the repository after
// changing one of them:
//
//	go run ./cmd/resource
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alzmqp00/lagbox/internal/resource"
)

//go:embed lagbox.manifest
var manifest []byte

func main() {
	out := flag.String("out", filepath.Join("cmd", "lagbox"), "folder of the program's main package")
	preview := flag.String("png", "", "also write the icon in every size to this folder")
	flag.Parse()
	if err := run(*out, *preview); err != nil {
		fmt.Fprintln(os.Stderr, "resource:", err)
		os.Exit(1)
	}
}

func run(out, preview string) error {
	for _, arch := range resource.Arches {
		object, err := resource.Object(arch, manifest)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, resource.FileName(arch)), object, 0o644); err != nil {
			return err
		}
	}
	if preview == "" {
		return nil
	}
	if err := os.MkdirAll(preview, 0o755); err != nil {
		return err
	}
	for _, img := range resource.Icons() {
		data, err := resource.EncodePNG(img)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("icon-%d.png", img.Rect.Dx())
		if err := os.WriteFile(filepath.Join(preview, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
