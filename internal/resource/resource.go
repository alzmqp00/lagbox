package resource

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// Version is what the file properties show. It is not the version that
// `lagbox -version` prints: that one is set when a release is built.
var Version = [4]uint16{0, 1, 0, 0}

// The numbers Windows gives to kinds of resources.
const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtVersion   = 16
	rtManifest  = 24
)

const english = 0x0409

// Arches are the processors that a release has a Windows program for.
var Arches = []string{"amd64", "arm64"}

// FileName is the name by which the linker finds the object of one processor.
func FileName(arch string) string { return "resource_windows_" + arch + ".syso" }

type entry struct {
	kind, id uint32
	data     []byte
}

// Object makes a COFF object file with one .rsrc section. It holds no time, so
// the same source always gives the same bytes.
func Object(arch string, manifest []byte) ([]byte, error) {
	var machine, addr32nb uint16 // the second is "address from the start of the program"
	switch arch {
	case "amd64":
		machine, addr32nb = 0x8664, 3
	case "arm64":
		machine, addr32nb = 0xAA64, 2
	default:
		return nil, fmt.Errorf("no resources for %s", arch)
	}

	// Windows wants the entries in the order of kind, then number.
	var entries []entry
	var group buffer
	group.u16(0, 1, uint16(len(layouts)))
	for i, img := range Icons() {
		size := img.Rect.Dx()
		data := dib(img)
		if size == 256 {
			var err error
			if data, err = EncodePNG(img); err != nil {
				return nil, err
			}
		}
		id := uint32(i + 1)
		entries = append(entries, entry{rtIcon, id, data})
		group = append(group, byte(size), byte(size), 0, 0) // 256 is written as 0
		group.u16(1, 32)
		group.u32(uint32(len(data)))
		group.u16(uint16(id))
	}
	entries = append(entries,
		entry{rtGroupIcon, 1, group},
		entry{rtVersion, 1, versionInfo()},
		entry{rtManifest, 1, manifest})

	section, addresses := tree(entries)

	const headers = 20 + 40
	relocations := headers + len(section)
	symbols := relocations + 10*len(addresses)

	var b buffer
	b.u16(machine, 1)
	b.u32(0, uint32(symbols), 1) // no time, then where the one symbol is
	b.u16(0, 0)
	b = append(b, ".rsrc\x00\x00\x00"...)
	b.u32(0, 0, uint32(len(section)), headers, uint32(relocations), 0)
	b.u16(uint16(len(addresses)), 0)
	b.u32(0x40000040) // initialized data that can be read
	b = append(b, section...)
	for _, at := range addresses {
		b.u32(at, 0) // relative to symbol 0
		b.u16(addr32nb)
	}
	b = append(b, ".rsrc\x00\x00\x00"...)
	b.u32(0) // value
	b.u16(1, 0)
	b = append(b, 3, 0) // a static symbol
	b.u32(4)            // an empty table of long names
	return b, nil
}

// tree builds the section: directories by kind, number and language, then the
// descriptions of the data, then the data. It also returns the places that
// hold an address, which the linker has to move.
func tree(entries []entry) (section []byte, addresses []uint32) {
	var kinds []uint32
	count := map[uint32]int{}
	for _, e := range entries {
		if count[e.kind] == 0 {
			kinds = append(kinds, e.kind)
		}
		count[e.kind]++
	}

	const head, item, description = 16, 8, 16
	const sub = 0x80000000 // the entry leads to another directory
	kindDir := head + item*len(kinds)
	idDir := kindDir + head*len(kinds) + item*len(entries)
	descriptions := idDir + (head+item)*len(entries)
	data := descriptions + description*len(entries)

	var b buffer
	directory := func(n int) {
		b.u32(0, 0, 0)
		b.u16(0, uint16(n)) // no entries with names, n with numbers
	}
	directory(len(kinds))
	at := kindDir
	for _, k := range kinds {
		b.u32(k, sub|uint32(at))
		at += head + item*count[k]
	}
	i := 0
	for _, k := range kinds {
		directory(count[k])
		for range count[k] {
			b.u32(entries[i].id, sub|uint32(idDir+(head+item)*i))
			i++
		}
	}
	for i := range entries {
		directory(1)
		b.u32(english, uint32(descriptions+description*i))
	}
	var rest buffer
	for _, e := range entries {
		addresses = append(addresses, uint32(len(b)))
		b.u32(uint32(data+len(rest)), uint32(len(e.data)), 0, 0)
		rest = append(rest, e.data...)
		rest.align(8)
	}
	return append(b, rest...), addresses
}

// versionInfo is a VS_VERSIONINFO block.
func versionInfo() []byte {
	v := Version
	high, low := uint32(v[0])<<16|uint32(v[1]), uint32(v[2])<<16|uint32(v[3])
	var fixed buffer
	fixed.u32(0xFEEF04BD, 0x00010000, high, low, high, low,
		0x3F, 0, // no flags such as debug
		0x00040004, 1, 0, // a program for 32-bit and 64-bit Windows
		0, 0) // no date

	number := fmt.Sprintf("%d.%d.%d.%d", v[0], v[1], v[2], v[3])
	var texts [][]byte
	for _, s := range [][2]string{
		{"FileDescription", "lagbox"},
		{"FileVersion", number},
		{"LegalCopyright", "MIT License"},
		{"OriginalFilename", "lagbox.exe"},
		{"ProductName", "lagbox"},
		{"ProductVersion", number},
	} {
		var value buffer
		value.wide(s[1])
		texts = append(texts, block(s[0], 1, len(value)/2, value)) // text is counted in characters
	}
	var translation buffer
	translation.u16(english, 1200) // 1200 is UTF-16

	return block("VS_VERSION_INFO", 0, len(fixed), fixed,
		block("StringFileInfo", 1, 0, nil, block("040904B0", 1, 0, nil, texts...)),
		block("VarFileInfo", 1, 0, nil, block("Translation", 0, len(translation), translation)))
}

// block is the shape all parts of version information have: a length, a name, a
// value and smaller blocks, each starting on 4 bytes.
func block(key string, kind, valueLength int, value []byte, children ...[]byte) []byte {
	var b buffer
	b.u16(0, uint16(valueLength), uint16(kind))
	b.wide(key)
	b.align(4)
	b = append(b, value...)
	for _, c := range children {
		b.align(4)
		b = append(b, c...)
	}
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

// buffer collects little-endian numbers.
type buffer []byte

func (b *buffer) u16(values ...uint16) {
	for _, v := range values {
		*b = binary.LittleEndian.AppendUint16(*b, v)
	}
}

func (b *buffer) u32(values ...uint32) {
	for _, v := range values {
		*b = binary.LittleEndian.AppendUint32(*b, v)
	}
}

// wide adds text in UTF-16 with the zero that ends it.
func (b *buffer) wide(s string) {
	b.u16(utf16.Encode([]rune(s))...)
	b.u16(0)
}

func (b *buffer) align(n int) {
	for len(*b)%n != 0 {
		*b = append(*b, 0)
	}
}
