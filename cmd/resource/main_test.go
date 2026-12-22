package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/alzmqp00/lagbox/internal/resource"
)

// walk follows the directories of a .rsrc section and collects the data by
// kind and number.
func walk(t *testing.T, section []byte) map[[2]uint32][]byte {
	t.Helper()
	u32 := binary.LittleEndian.Uint32
	entries := func(at uint32) (all [][2]uint32) {
		n := uint32(binary.LittleEndian.Uint16(section[at+14:]))
		last := int64(-1)
		for i := range n {
			e := section[at+16+8*i:]
			if int64(u32(e)) <= last {
				t.Errorf("entry %d comes after %d, but Windows wants them sorted", u32(e), last)
			}
			last = int64(u32(e))
			all = append(all, [2]uint32{u32(e), u32(e[4:]) &^ 0x80000000})
		}
		return all
	}
	found := map[[2]uint32][]byte{}
	for _, kind := range entries(0) {
		for _, id := range entries(kind[1]) {
			for _, language := range entries(id[1]) {
				start, size := u32(section[language[1]:]), u32(section[language[1]+4:])
				found[[2]uint32{kind[0], id[0]}] = section[start : start+size]
			}
		}
	}
	return found
}

func TestObjects(t *testing.T) {
	folder := t.TempDir()
	if err := run(folder, ""); err != nil {
		t.Fatal(err)
	}
	for arch, machine := range map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64} {
		f, err := pe.Open(filepath.Join(folder, resource.FileName(arch)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if f.Machine != machine || f.TimeDateStamp != 0 || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
			t.Fatalf("%s: unexpected header %+v", arch, f.FileHeader)
		}
		section, err := f.Sections[0].Data()
		if err != nil {
			t.Fatal(err)
		}
		found := walk(t, section)
		if len(f.Sections[0].Relocs) != len(found) {
			t.Errorf("%s: %d addresses to move for %d resources", arch, len(f.Sections[0].Relocs), len(found))
		}
		if !bytes.Equal(found[[2]uint32{24, 1}], manifest) {
			t.Errorf("%s: the manifest is not there", arch)
		}
		if v := found[[2]uint32{16, 1}]; len(v) < 6 || int(binary.LittleEndian.Uint16(v)) != len(v) {
			t.Errorf("%s: the version information has a wrong length", arch)
		}
		checkIcons(t, found)
	}
}

// checkIcons follows the list of icon images as Windows does.
func checkIcons(t *testing.T, found map[[2]uint32][]byte) {
	t.Helper()
	group := found[[2]uint32{14, 1}]
	want := []int{16, 20, 24, 32, 40, 48, 64, 256}
	if len(group) != 6+14*len(want) {
		t.Fatalf("the list of icons has %d bytes", len(group))
	}
	for i, size := range want {
		e := group[6+14*i:]
		image := found[[2]uint32{3, uint32(binary.LittleEndian.Uint16(e[12:]))}]
		if int(e[0]) != size%256 || int(binary.LittleEndian.Uint32(e[8:])) != len(image) {
			t.Errorf("wrong entry for %d pixels", size)
		}
		if size == 256 {
			c, err := png.DecodeConfig(bytes.NewReader(image))
			if err != nil || c.Width != 256 || c.Height != 256 {
				t.Errorf("the large image: %v", err)
			}
		} else if n := 40 + 4*size*size + (size+31)/32*4*size; len(image) != n {
			t.Errorf("%d pixels: %d bytes, want %d", size, len(image), n)
		}
	}
}

func TestManifestIsXML(t *testing.T) {
	d := xml.NewDecoder(bytes.NewReader(manifest))
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

// The bars must have hard edges: apart from the round corners, every pixel has
// one of the three colours.
func TestBarsAreSharp(t *testing.T) {
	for _, img := range resource.Icons() {
		size := img.Rect.Dx()
		for y := range size {
			for x := range size {
				c := img.NRGBAAt(x, y)
				if c.A != 255 {
					continue
				}
				if v := [3]uint8{c.R, c.G, c.B}; v != [3]uint8{0x2D, 0x2D, 0x30} && v != [3]uint8{0xC8, 0xC8, 0xC8} && v != [3]uint8{0xE8, 0x59, 0x0C} {
					t.Fatalf("%d pixels: mixed colour %v at %d,%d", size, v, x, y)
				}
			}
		}
	}
}

func TestPreviews(t *testing.T) {
	folder := t.TempDir()
	if err := run(folder, filepath.Join(folder, "png")); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join(folder, "png"))
	if err != nil || len(files) != len(resource.Icons()) {
		t.Errorf("%d previews, %v", len(files), err)
	}
}
