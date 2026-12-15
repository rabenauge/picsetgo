package texture

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// GBIX/GCIX can precede multiple kinds of texture. The chunk tag and, for
// PVRT, its layout byte distinguish the platform.
func (d *document) sega() error {
	b, err := d.read(0, 16)
	if err != nil {
		return err
	}
	off := int64(0)
	t := &d.t
	if string(b[:4]) == "GBIX" || string(b[:4]) == "GCIX" {
		n := le.Uint32(b[4:])
		if n < 4 {
			return errHeader
		}
		t.NativeFlags["globalIndex"] = le.Uint32(b[8:])
		if d.m.Format == "gvr" {
			t.NativeFlags["globalIndex"] = be.Uint32(b[8:])
		}
		off = 8 + int64(n)
		b, err = d.read(off, 16)
		if err != nil {
			return err
		}
	}
	d.m.Variant = string(b[:4])
	size := le.Uint32(b[4:])
	if size < 8 {
		return errHeader
	}
	p, layout := b[8], b[9]
	d.w, d.h = u16(b[12:]), u16(b[14:])
	switch d.m.Variant {
	case "GVRT":
		if d.m.Format != "gvr" {
			return errHeader
		}
		d.w, d.h = big16(b[12:]), big16(b[14:])
		f := gxtexture.PixelFormat(b[11])
		d.gx(f)
		t.NativeFlags["flags"] = uint32(b[10] & 15)
		if b[10]&8 != 0 {
			d.gxPalette(uint32(b[10]>>4), uint32(f.PaletteLimit()))
		}
		d.mipFlag(b[10]&1 != 0)
	case "XVRT":
		if d.m.Format != "xvr" || size < 56 {
			return errHeader
		}
		b, err = d.read(off+8, 56)
		if err != nil {
			return err
		}
		t.Platform = "Xbox"
		flags, id := le.Uint32(b), le.Uint32(b[4:])
		t.NativeFlags["flags"], t.NativeFlags["globalIndex"] = flags, le.Uint32(b[8:])
		d.w, d.h = u16(b[12:]), u16(b[14:])
		d.mipFlag(flags&1 != 0)
		d.xbox(id, map[uint32]string{1: "ARGB8888", 2: "RGB565", 3: "ARGB1555", 4: "ARGB4444", 6: "DXT1", 7: "DXT3", 8: "DXT3", 9: "DXT5", 10: "DXT5", 11: "ARGB8888", 12: "RGB565", 13: "ARGB1555", 14: "ARGB4444", 17: "A8", 18: "XRGB1555", 19: "XRGB8888"}[id])
	case "PVRT":
		t.NativeFlags["layout"], t.NativeFlags["pixelFormat"] = uint32(layout), uint32(p)
		if layout >= 0x70 && layout <= 0x7c {
			if d.m.Format != "xvr" {
				return errHeader
			}
			t.Platform = "Xbox"
			if layout >= 0x73 {
				d.block(fmt.Sprintf("DXT%d", 1+(layout-0x73)/2))
				d.mipFlag(layout%2 == 0)
			} else {
				d.xbox(uint32(p), map[byte]string{2: "ARGB1555", 3: "XRGB1555", 4: "ARGB4444", 5: "RGB565", 6: "ARGB8888", 7: "XRGB8888", 19: "RGB565", 21: "ABGR8888", 23: "ABGR8888", 24: "ABGR8888"}[p])
				d.mipFlag(layout == 0x71)
			}
		} else {
			if d.m.Format != "pvr" || strings.IndexByte("\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0b\x0d\x10\x11\x12", layout) < 0 {
				return errHeader
			}
			t.Platform = "Dreamcast"
			t.TextureFormat = enum(uint32(p), "ARGB1555", "RGB565", "ARGB4444", "YUV422", "BUMP", "INDEX4", "ARGB8888")
			switch layout {
			case 5, 6:
				t.TextureFormat, t.BitsPerPixel = "INDEX4", 4
			case 7, 8:
				t.TextureFormat, t.BitsPerPixel = "INDEX8", 8
			case 3, 4, 0x10, 0x11:
				textureinfo.Block(t, "VQ", 2, 2, 1)
			default:
				if p <= 4 {
					t.BitsPerPixel = 16
				}
			}
			switch layout {
			case 2, 4, 6, 8, 0x11, 0x12:
				t.MipmapCount = uint32(bits.Len32(max(d.w, d.h)))
			}
		}
	default:
		return errHeader
	}
	return nil
}

func (d *document) xbox(id uint32, name string) {
	d.t.NativeFlags["format"] = id
	d.t.TextureFormat = name
	switch {
	case name == "":
		d.unknown(id)
	case strings.HasPrefix(name, "DXT"):
		d.block(name)
	case name == "A8":
		d.t.BitsPerPixel = 8
	case strings.HasSuffix(name, "8888"):
		d.t.BitsPerPixel = 32
	default:
		d.t.BitsPerPixel = 16
	}
}
