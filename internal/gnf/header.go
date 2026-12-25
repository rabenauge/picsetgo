// Package gnf parses PS4 GNF v2 headers for image and metadata readers.
package gnf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

const Thin1D = 13

type Directory struct {
	Count       int
	Alignment   uint32
	Start, Size int64
	descriptors []byte
}

type Texture struct {
	Width, Height, Pitch, Levels, Faces int
	ID, Number, TileMode, Type          uint32
	Offset, Size                        int64
	Pad                                 bool
	Channels                            [4]byte
	Swizzle                             string
}

func Open(read func(int64, int) ([]byte, error)) (*Directory, error) {
	h, err := read(0, 16)
	if err != nil {
		return nil, err
	}
	get := binary.LittleEndian.Uint32
	if string(h[:4]) != "GNF " || h[8] != 2 || h[9] == 0 || h[10] > 31 {
		return nil, errors.New("invalid or unsupported GNF v2 header")
	}
	d := &Directory{Count: int(h[9]), Alignment: 1 << h[10], Start: 8 + int64(get(h[4:])), Size: int64(get(h[12:]))}
	if d.Start < int64(16+32*d.Count) || d.Start >= d.Size || d.Start%int64(d.Alignment) != 0 {
		return nil, errors.New("invalid GNF directory size or alignment")
	}
	d.descriptors, err = read(16, 32*d.Count)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Directory) Texture(i int) (Texture, error) {
	if i < 0 || i >= d.Count {
		return Texture{}, fmt.Errorf("GNF texture %d out of range", i)
	}
	var w [8]uint32
	for j := range w {
		w[j] = binary.LittleEndian.Uint32(d.descriptors[i*32+j*4:])
	}
	t := Texture{
		Offset: d.Start + int64(w[0]), Size: int64(w[7]),
		ID: w[1] >> 20 & 63, Number: w[1] >> 26 & 15,
		Width: int(w[2]&0x3fff) + 1, Height: int(w[2]>>14&0x3fff) + 1,
		Levels: int(w[3]>>16&15) + 1, TileMode: w[3] >> 20 & 31, Pad: w[3]&(1<<25) != 0, Type: w[3] >> 28,
		Pitch: int(w[4]>>13&0x3fff) + 1, Faces: 1,
	}
	if t.Type == 11 {
		t.Faces = 6
	}
	if t.Size == 0 || t.Offset+t.Size > d.Size || t.Pitch < t.Width || t.Levels > bits.Len(uint(max(t.Width, t.Height))) {
		return Texture{}, errors.New("invalid GNF texture size, pitch or level count")
	}
	if (t.Type != 9 && t.Type != 11) || w[2]>>31 != 0 || w[3]&0xf000 != 0 || w[4]&8191 != 0 || w[5]&0x3ffffff != uint32(t.Faces-1)<<13 || w[6]&(1<<21) != 0 {
		return Texture{}, errors.New("unsupported GNF texture type, subresource range or compression")
	}
	var swizzle [4]byte
	for j := range t.Channels {
		c := byte(w[3] >> (3 * j) & 7)
		if c == 2 || c == 3 {
			return Texture{}, errors.New("invalid GNF channel selector")
		}
		if c >= 4 {
			c -= 2
		}
		t.Channels[j], swizzle[j] = c, "01rgba"[c]
	}
	t.Swizzle = string(swizzle[:])
	return t, nil
}

type Format struct {
	Name, BC          string
	Bytes, Block      int
	SRGB, HDR, Signed bool
}

func (t Texture) Format() Format {
	f := Format{Block: 4, Bytes: 16, SRGB: t.Number == 9, Signed: t.Number == 1}
	color := t.Number == 0 || f.SRGB
	switch {
	case t.ID == 10 && color:
		f.Name, f.Block, f.Bytes = "RGBA8_UNORM", 1, 4
	case t.ID >= 35 && t.ID <= 37 && color:
		f.Name = []string{"BC1_UNORM", "BC2_UNORM", "BC3_UNORM"}[t.ID-35]
		f.BC = []string{"DXT1", "DXT3", "DXT5"}[t.ID-35]
		if t.ID == 35 {
			f.Bytes = 8
		}
	case (t.ID == 38 || t.ID == 39) && t.Number <= 1:
		f.Name = "BC5"
		if t.ID == 38 {
			f.Name, f.Bytes = "BC4", 8
		}
		if f.Signed {
			f.Name += "_SNORM"
		} else {
			f.Name += "_UNORM"
		}
		f.BC = f.Name
	case t.ID == 40 && t.Number <= 1:
		f.HDR, f.Name = true, "BC6H_UF16"
		if f.Signed {
			f.Name = "BC6H_SF16"
		}
	case t.ID == 41 && color:
		f.Name, f.BC = "BC7_UNORM", "BC7"
	default:
		return Format{}
	}
	return f
}
