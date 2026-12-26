package gxt

import (
	"encoding/binary"
	"image"
	"image/color"

	native "github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

func pixels(read native.ReadFunc, t native.Texture, s native.Surface) (*image.NRGBA, error) {
	if err := imagelimit.Dimensions(s.Width, s.Height); err != nil {
		return nil, err
	}
	var pal []color.NRGBA
	if t.Colors != 0 {
		b, err := read(t.PaletteOffset, t.Colors*4)
		if err != nil {
			return nil, err
		}
		pal = make([]color.NRGBA, t.Colors)
		for i := range pal {
			pal[i] = channels(t.Channels, [4]byte(b[4*i:]))
		}
	}
	// A byte stride can end between texels, especially on 24-bit rows.
	// Skip all padding, even when a file declares a very large pitch.
	if t.Layout == native.Strided {
		img := image.NewNRGBA(image.Rect(0, 0, s.Width, s.Height))
		stride := s.Size / int64(s.Height)
		for y := range s.Height {
			row, err := read(s.Offset+int64(y)*stride, (s.Width*t.Bits+7)/8)
			if err != nil {
				return nil, err
			}
			for x := range s.Width {
				img.SetNRGBA(x, y, sample(&t, row, pal, x))
			}
		}
		return img, nil
	}
	src, err := read(s.Offset, int(s.Size))
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, s.Width, s.Height))
	switch {
	case t.PV != 0:
		decodePV(img, t, s, src)
	case t.BlockBytes != 0:
		decodeBlocks(img, t, s, src)
	default:
		for y := range s.Height {
			for x := range s.Width {
				i := address(t.Layout, s, x, y)
				img.SetNRGBA(x, y, sample(&t, src, pal, i))
			}
		}
	}
	return img, nil
}

func address(layout uint32, s native.Surface, x, y int) int {
	switch layout {
	case native.Swizzled, native.Arbitrary:
		return pvrtc.MortonIndex(x, y, s.Cols, s.Rows)
	case native.Tiled:
		return (y/32*s.Cols/32+x/32)*1024 + y%32*32 + x%32
	}
	return y*s.Cols + x
}

func five(v uint16) byte { v &= 31; return byte(v<<3 | v>>2) }

func sample(t *native.Texture, src []byte, pal []color.NRGBA, i int) color.NRGBA {
	switch t.Colors {
	case 16:
		return pal[(src[i/2]>>uint(4*(i&1)))&15]
	case 256:
		return pal[src[i]]
	}
	b := src[i*(t.Bits/8):]
	var p [4]byte
	switch t.ID >> 24 {
	case 0:
		p[0] = b[0]
	case 7:
		p[0], p[1] = b[0], b[1]
	case 0x98:
		p = [4]byte{b[0], b[1], b[2], 255}
	case 0x0c:
		p = [4]byte(b)
	case 2:
		p = [4]byte{(b[0] & 15) * 17, (b[0] >> 4) * 17, (b[1] & 15) * 17, (b[1] >> 4) * 17}
	case 4:
		v := binary.LittleEndian.Uint16(b)
		if t.ID&0x2000 == 0 {
			p = [4]byte{five(v), five(v >> 5), five(v >> 10), byte(v>>15) * 255}
		} else {
			p = [4]byte{byte(v&1) * 255, five(v >> 1), five(v >> 6), five(v >> 11)}
		}
	case 5:
		v := binary.LittleEndian.Uint16(b)
		g := byte(v >> 5 & 63)
		p = [4]byte{five(v), g<<2 | g>>4, five(v >> 11), 255}
	}
	return channels(t.Channels, p)
}

// The input components are in little-endian storage order. The GXM
// swizzle also lets a texture replicate components or force opaque alpha.
func channels(order string, p [4]byte) color.NRGBA {
	r, g, b, a := p[0], p[1], p[2], p[3]
	switch order {
	case "ABGR":
		return color.NRGBA{r, g, b, a}
	case "ARGB":
		return color.NRGBA{b, g, r, a}
	case "RGBA":
		return color.NRGBA{a, b, g, r}
	case "BGRA":
		return color.NRGBA{g, b, a, r}
	case "1BGR", "BGR":
		return color.NRGBA{r, g, b, 255}
	case "1RGB", "RGB":
		return color.NRGBA{b, g, r, 255}
	case "RGB1":
		return color.NRGBA{a, b, g, 255}
	case "BGR1":
		return color.NRGBA{g, b, a, 255}
	case "GR":
		return color.NRGBA{r, g, 0, 255}
	case "00GR":
		return color.NRGBA{r, g, 0, 0}
	case "GRRR":
		return color.NRGBA{r, r, r, g}
	case "RGGG":
		return color.NRGBA{g, g, g, r}
	case "GRGR":
		return color.NRGBA{r, g, r, g}
	case "00RG":
		return color.NRGBA{g, r, 0, 0}
	case "R":
		return color.NRGBA{r, 0, 0, 255}
	case "000R":
		return color.NRGBA{r, 0, 0, 0}
	case "111R":
		return color.NRGBA{r, 255, 255, 255}
	case "RRRR":
		return color.NRGBA{r, r, r, r}
	case "0RRR":
		return color.NRGBA{r, r, r, 0}
	case "1RRR":
		return color.NRGBA{r, r, r, 255}
	case "R000":
		return color.NRGBA{0, 0, 0, r}
	case "R111":
		return color.NRGBA{255, 255, 255, r}
	}
	panic("unhandled GXM channel order")
}

func decodeBlocks(img *image.NRGBA, t native.Texture, s native.Surface, b []byte) {
	decode := texturemobile.ETC1.DecodeETCBlock
	if t.Codec != "ETC1" {
		decode = texturebc.RGBADecoder(t.Codec)
	}
	var texels [16][4]byte
	for y := 0; y < s.Height; y += 4 {
		for x := 0; x < s.Width; x += 4 {
			off := address(t.Layout, s, x/4, y/4) * t.BlockBytes
			decode(b[off:off+t.BlockBytes], &texels)
			for dy := range min(4, s.Height-y) {
				for dx := range min(4, s.Width-x) {
					img.SetNRGBA(x+dx, y+dy, channels(t.Channels, texels[dy*4+dx]))
				}
			}
		}
	}
}

func decodePV(img *image.NRGBA, t native.Texture, s native.Surface, b []byte) {
	// PVRTC1 already reads Morton words. PVRTC2 expects linear words.
	w, h := s.Cols*t.PV.WordWidth(), s.Rows*4
	if t.PV.IsV2() && (t.Layout == native.Swizzled || t.Layout == native.Arbitrary) {
		linear := make([]byte, len(b))
		for y := range s.Rows {
			for x := range s.Cols {
				off := address(t.Layout, s, x, y) * 8
				copy(linear[(y*s.Cols+x)*8:], b[off:off+8])
			}
		}
		b = linear
	}
	t.PV.Decode(b, w, h, t.Channels == "1BGR", func(x, y int, p [4]byte) {
		img.SetNRGBA(x, y, color.NRGBA{p[0], p[1], p[2], p[3]})
	})
}
