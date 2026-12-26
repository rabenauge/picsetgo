// Package gxt parses the little-endian PlayStation Vita GXT v3 directory.
package gxt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

const (
	Magic     = "GXT\x00"
	Version   = 0x10000003
	Swizzled  = 0
	Linear    = 0x60000000
	Tiled     = 0x80000000
	Arbitrary = 0xa0000000
	Strided   = 0xc0000000
)

var le = binary.LittleEndian

type Directory struct {
	Count      int
	Start, End int64
	p4, p8     uint32
	palettes   int64
}

func header(b []byte) (Directory, error) {
	if len(b) < 32 {
		return Directory{}, io.ErrUnexpectedEOF
	}
	if string(b[:4]) != Magic {
		return Directory{}, errors.New("invalid GXT signature")
	}
	if v := le.Uint32(b[4:]); v != Version {
		return Directory{}, fmt.Errorf("unsupported GXT version %#x", v)
	}
	n := int64(le.Uint32(b[8:]))
	start := int64(le.Uint32(b[12:]))
	end := start + int64(le.Uint32(b[16:]))
	p4, p8 := le.Uint32(b[20:]), le.Uint32(b[24:])
	palettes := end - int64(p4)*64 - int64(p8)*1024
	if n == 0 || start < 32+n*32 || palettes <= start {
		return Directory{}, errors.New("invalid GXT directory or palette extent")
	}
	if end > imagelimit.MaxBytes {
		return Directory{}, imagelimit.ErrInputTooLarge
	}
	return Directory{Count: int(n), Start: start, End: end, p4: p4, p8: p8, palettes: palettes}, nil
}

type Texture struct {
	Width, Height, Levels, Index, Count int
	Start, Size                         int64
	Layout, ID, Flags, PaletteIndex     uint32
	PaletteOffset                       int64
	PaletteCount                        uint32
	Format
}

func (d Directory) texture(index int, b []byte) (Texture, error) {
	if len(b) < 32 {
		return Texture{}, io.ErrUnexpectedEOF
	}
	t := Texture{
		Index: index, Count: d.Count, Start: int64(le.Uint32(b)), Size: int64(le.Uint32(b[4:])),
		PaletteIndex: le.Uint32(b[8:]), Flags: le.Uint32(b[12:]),
		Layout: le.Uint32(b[16:]), ID: le.Uint32(b[20:]),
		Width: int(le.Uint16(b[24:])), Height: int(le.Uint16(b[26:])), Levels: max(1, int(b[28])),
	}
	if t.Start < d.Start || t.Size == 0 || t.Start+t.Size > d.palettes || t.Width == 0 || t.Height == 0 || t.Levels > bits.Len(uint(max(t.Width, t.Height))) {
		return Texture{}, fmt.Errorf("invalid GXT texture %d", index)
	}
	t.Format = PixelFormat(t.ID)
	switch t.Colors {
	case 16:
		t.PaletteCount = d.p4
		t.PaletteOffset = d.palettes + int64(t.PaletteIndex)*64
	case 256:
		t.PaletteCount = d.p8
		t.PaletteOffset = d.End - int64(d.p8)*1024 + int64(t.PaletteIndex)*1024
	}
	if t.Colors != 0 && t.PaletteIndex >= t.PaletteCount {
		return Texture{}, fmt.Errorf("invalid GXT texture %d palette %d", index, t.PaletteIndex)
	}
	return t, nil
}

func (t Texture) LayoutName() string {
	switch t.Layout {
	case Swizzled:
		return "Morton"
	case Arbitrary:
		return "Morton (padded)"
	case Linear:
		return "linear"
	case Strided:
		return "linear strided"
	case Tiled:
		return "tiled 32x32"
	}
	return fmt.Sprintf("%#x", t.Layout)
}

type Format struct {
	Name, Channels, Codec    string
	Bits, Colors, BlockBytes int
	PV                       pvrtc.Format
}

// GXM orders components from the most significant bits to the least.
func PixelFormat(id uint32) Format {
	if id&0x00ff8fff != 0 {
		return Format{}
	}
	base, s := byte(id>>24), id>>12&7
	var f Format
	channels := []string{"ABGR", "ARGB", "RGBA", "BGRA", "1BGR", "1RGB", "RGB1", "BGR1"}
	one := []string{"R", "000R", "111R", "RRRR", "0RRR", "1RRR", "R000", "R111"}
	two := []string{"GR", "00GR", "GRRR", "RGGG", "GRGR", "00RG"}
	three := []string{"BGR", "RGB"}
	switch base {
	case 0:
		f.Name, f.Bits, channels = "U8", 8, one
	case 2:
		f.Name, f.Bits = "U4U4U4U4", 16
	case 4:
		f.Name, f.Bits = "U1U5U5U5", 16
		if s&2 != 0 {
			f.Name = "U5U5U5U1"
		}
	case 5:
		f.Name, f.Bits, channels = "U5U6U5", 16, three
	case 7:
		f.Name, f.Bits, channels = "U8U8", 16, two
	case 0x0c:
		f.Name, f.Bits = "U8U8U8U8", 32
	case 0x98:
		f.Name, f.Bits, channels = "U8U8U8", 24, three
	case 0x94:
		f.Name, f.Bits, f.Colors = "P4", 4, 16
	case 0x95:
		f.Name, f.Bits, f.Colors = "P8", 8, 256
	case 0x80, 0x81, 0x82, 0x83:
		if s != 0 && s != 4 {
			return Format{}
		}
		f.PV = pvrtc.V1_2BPP + pvrtc.Format(base-0x80)
		f.Name = []string{"PVRTC1_2BPP", "PVRTC1_4BPP", "PVRTC2_2BPP", "PVRTC2_4BPP"}[base-0x80]
		f.Bits = f.PV.BitsPerPixel()
	case 0x84:
		f.Name, f.Codec, f.BlockBytes, f.Bits, channels = "ETC1", "ETC1", 8, 4, []string{"BGR"}
	case 0x85, 0x86, 0x87:
		if s != 0 && s != 4 {
			return Format{}
		}
		f.Name = []string{"BC1", "BC2", "BC3"}[base-0x85]
		f.Codec = []string{"DXT1", "DXT3", "DXT5"}[base-0x85]
		f.BlockBytes = 16
		if base == 0x85 {
			f.BlockBytes = 8
		}
		f.Bits = f.BlockBytes / 2
	case 0x88, 0x89, 0x8a, 0x8b:
		f.Name = []string{"BC4_UNORM", "BC4_SNORM", "BC5_UNORM", "BC5_SNORM"}[base-0x88]
		f.Codec = f.Name
		if base < 0x8a {
			f.BlockBytes, f.Bits, channels = 8, 4, one
		} else {
			f.BlockBytes, f.Bits, channels = 16, 8, two
		}
	default:
		return Format{}
	}
	if int(s) >= len(channels) {
		return Format{}
	}
	f.Channels = channels[s]
	return f
}

// Surface dimensions are visible pixels. Cols and Rows count storage
// units (pixels, 4x4 blocks or PVRTC words). Strided rows use Size / Height bytes.
type Surface struct {
	Width, Height, Cols, Rows int
	Offset, Size              int64
}

func pow2(n int) int { return 1 << bits.Len(uint(n-1)) }

func (t Texture) Level(level int) (Surface, error) {
	if level < 0 || level >= t.Levels {
		return Surface{}, fmt.Errorf("GXT mip level %d out of range", level)
	}
	if t.Bits == 0 {
		return Surface{}, fmt.Errorf("unsupported GXT format %#x", t.ID)
	}
	switch t.Layout {
	case Swizzled, Arbitrary, Linear:
	case Tiled:
		if t.Codec != "" || t.PV != 0 {
			return Surface{}, errors.New("unsupported compressed tiled GXT")
		}
	case Strided:
		if t.Levels != 1 || t.Codec != "" || t.PV != 0 || t.Size%int64(t.Height) != 0 || t.Size/int64(t.Height) < int64((t.Width*t.Bits+7)/8) {
			return Surface{}, errors.New("invalid or unsupported GXT stride")
		}
		return Surface{t.Width, t.Height, t.Width, t.Height, t.Start, t.Size}, nil
	default:
		return Surface{}, fmt.Errorf("unsupported GXT texture type %#x", t.Layout)
	}
	// A mip chain normally halves the padded base footprint. For linear
	// images also accept rows with just eight-pixel alignment, or tight
	// rows when the aligned chain cannot fit the descriptor.
	type packing int
	const (
		padded packing = iota
		rows
		tight
	)
	for mode := padded; mode <= tight; mode++ {
		var selected Surface
		off := t.Start
		for i := range t.Levels {
			w, h := max(1, t.Width>>i), max(1, t.Height>>i)
			x, y := w, h
			if t.Layout == Swizzled || t.Layout == Arbitrary || (mode == padded && t.Levels > 1) {
				x, y = max(1, pow2(t.Width)>>i), max(1, pow2(t.Height)>>i)
			}
			switch t.Layout {
			case Tiled:
				x, y = (x+31)&^31, (y+31)&^31
			case Linear:
				if mode != tight && t.PV == 0 {
					x = (x + 7) &^ 7
				}
			}
			var size int64
			switch {
			case t.PV != 0:
				if !t.PV.ValidDimensions(x, y) {
					return Surface{}, errors.New("unsupported GXT PVRTC dimensions")
				}
				x, y = t.PV.WordGrid(x, y)
				size = int64(x) * int64(y) * 8
			case t.BlockBytes != 0:
				x, y = (x+3)/4, (y+3)/4
				size = int64(x) * int64(y) * int64(t.BlockBytes)
			default:
				if t.Bits == 4 && t.Layout == Linear {
					x = (x + 1) &^ 1
				}
				size = (int64(x)*int64(y)*int64(t.Bits) + 7) / 8
			}
			if i == level {
				selected = Surface{w, h, x, y, off, size}
			}
			off += size
		}
		if off <= t.Start+t.Size {
			return selected, nil
		}
		if t.Layout != Linear {
			break
		}
	}
	return Surface{}, io.ErrUnexpectedEOF
}

// ReadFunc returns exactly n bytes at a file-relative offset or an error.
type ReadFunc func(off int64, n int) ([]byte, error)

func Open(read ReadFunc) (Directory, error) {
	b, err := read(0, 32)
	if err != nil {
		return Directory{}, err
	}
	return header(b)
}

func (d Directory) ReadTexture(read ReadFunc, index int) (Texture, error) {
	if index < 0 || index >= d.Count {
		return Texture{}, fmt.Errorf("GXT texture %d out of range", index)
	}
	b, err := read(32+int64(index)*32, 32)
	if err != nil {
		return Texture{}, err
	}
	return d.texture(index, b)
}
