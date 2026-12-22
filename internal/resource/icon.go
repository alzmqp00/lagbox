// Package resource makes the icon, the manifest and the version information
// that Windows reads from lagbox.exe, as object files that Go's linker takes in.
package resource

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// layout places the icon in one size. All numbers are whole pixels, so that the
// edges of the bars are sharp: only the round corners are smoothed.
type layout struct {
	size, radius int
	left, width  int // of the first bar, and of every bar
	gap, base    int // base is the line the bars stand on
	heights      [4]int
}

// The third bar is the moment of the lag.
const lag = 2

// Each size has its own numbers. A scaled drawing would blur the small ones.
var layouts = []layout{
	{16, 2, 2, 2, 1, 13, [4]int{3, 5, 10, 4}},
	{20, 3, 2, 3, 1, 16, [4]int{4, 6, 12, 5}},
	{24, 3, 3, 3, 2, 19, [4]int{5, 7, 14, 6}},
	{32, 4, 5, 4, 2, 26, [4]int{6, 9, 20, 8}},
	{40, 5, 6, 5, 3, 32, [4]int{8, 11, 24, 9}},
	{48, 6, 6, 6, 4, 39, [4]int{9, 13, 30, 11}},
	{64, 8, 9, 8, 5, 52, [4]int{12, 17, 40, 15}},
	{256, 32, 34, 32, 20, 208, [4]int{48, 68, 160, 60}},
}

var (
	dark   = color.NRGBA{0x2D, 0x2D, 0x30, 0xFF}
	light  = color.NRGBA{0xC8, 0xC8, 0xC8, 0xFF}
	orange = color.NRGBA{0xE8, 0x59, 0x0C, 0xFF}
)

// draw paints one size. It counts samples with whole numbers, because floating
// point may round differently on another processor and change the bytes.
func (l layout) draw() *image.NRGBA {
	const n = 16       // samples along one side of a pixel
	const unit = 2 * n // one pixel, so that the middle of a sample is a whole number
	end, r := l.size*unit, l.radius*unit
	img := image.NewNRGBA(image.Rect(0, 0, l.size, l.size))
	for py := range l.size {
		for px := range l.size {
			var red, green, blue, inside int
			for sy := range n {
				for sx := range n {
					x, y := px*unit+2*sx+1, py*unit+2*sy+1
					dx, dy := max(r-x, x-(end-r), 0), max(r-y, y-(end-r), 0)
					if dx*dx+dy*dy > r*r {
						continue
					}
					c := l.at(px, py)
					red, green, blue, inside = red+int(c.R), green+int(c.G), blue+int(c.B), inside+1
				}
			}
			if inside == 0 {
				continue
			}
			half := inside / 2
			img.SetNRGBA(px, py, color.NRGBA{
				uint8((red + half) / inside),
				uint8((green + half) / inside),
				uint8((blue + half) / inside),
				uint8((inside*255 + n*n/2) / (n * n)),
			})
		}
	}
	return img
}

// at is the colour of a pixel inside the square.
func (l layout) at(x, y int) color.NRGBA {
	for i, h := range l.heights {
		left := l.left + i*(l.width+l.gap)
		if x >= left && x < left+l.width && y >= l.base-h && y < l.base {
			if i == lag {
				return orange
			}
			return light
		}
	}
	return dark
}

// Icons draws every size, from the smallest to the largest.
func Icons() []*image.NRGBA {
	var all []*image.NRGBA
	for _, l := range layouts {
		all = append(all, l.draw())
	}
	return all
}

// EncodePNG writes a picture the way it goes into the program.
func EncodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
	return b.Bytes(), err
}

// dib is the old bitmap form of an icon image: a header, the pixels from the
// bottom row up, and a mask of the pixels that are not there at all.
func dib(img *image.NRGBA) []byte {
	size := img.Rect.Dx()
	stride := (size + 31) / 32 * 4 // a row of the mask ends on 4 bytes
	var b buffer
	b.u32(40, uint32(size), uint32(2*size)) // the height counts the mask too
	b.u16(1, 32)
	b.u32(0, uint32(size*size*4+size*stride), 0, 0, 0, 0)
	for y := size - 1; y >= 0; y-- {
		for x := range size {
			c := img.NRGBAAt(x, y)
			b = append(b, c.B, c.G, c.R, c.A)
		}
	}
	for y := size - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := range size {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		b = append(b, row...)
	}
	return b
}
