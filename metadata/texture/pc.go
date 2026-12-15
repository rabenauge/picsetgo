package texture

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/vtfformat"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

func (d *document) block(name string) {
	d.t.TextureFormat = name
	family, _ := ddsfile.LegacyBlock(name)
	if family == "" {
		family, _, _ = strings.Cut(name, "_")
	}
	textureinfo.BC(&d.t, family)
	if name == "DXT2" || name == "DXT4" {
		d.t.AlphaMode = "Premultiplied"
	}
}

func (d *document) vtf() error {
	b, err := d.read(0, 63)
	if err != nil {
		return err
	}
	if string(b[:4]) != "VTF\x00" || le.Uint32(b[4:]) != 7 {
		return errHeader
	}
	minor := le.Uint32(b[8:])
	size := 63
	if minor >= 3 {
		size = 80
	} else if minor == 2 {
		size = 65
	}
	if le.Uint32(b[12:]) < uint32(size) {
		return errHeader
	}
	b, err = d.read(0, size)
	if err != nil {
		return err
	}
	d.m.Variant = fmt.Sprintf("7.%d", minor)
	d.w, d.h = u16(b[16:]), u16(b[18:])
	t := &d.t
	flags, id := le.Uint32(b[20:]), le.Uint32(b[52:])
	t.NativeFlags = map[string]uint32{"flags": flags, "imageFormat": id}
	t.SRGB = flags&0x40 != 0
	t.TextureCount, t.MipmapCount = u16(b[24:]), uint32(b[56])
	if minor >= 2 {
		t.Depth = u16(b[63:])
	}
	if flags&0x4000 != 0 {
		t.FaceCount = 6
		if minor < 5 && u16(b[26:]) != 0xffff {
			t.FaceCount++
		}
	}
	t.WrapMode = map[string]string{}
	for axis, mask := range map[string]uint32{"s": 4, "t": 8, "u": 0x2000000} {
		if axis == "u" && t.Depth <= 1 {
			continue
		}
		t.WrapMode[axis] = "Repeat"
		if flags&mask != 0 {
			t.WrapMode[axis] = "Clamp"
		}
	}
	switch {
	case flags&1 != 0:
		t.FilterMode = map[string]string{"min": "Nearest", "mag": "Nearest"}
	case flags&16 != 0:
		t.FilterMode = map[string]string{"min": "Anisotropic"}
	case flags&2 != 0:
		t.FilterMode = map[string]string{"min": "LinearMipmapLinear"}
	}
	if id == 7 {
		t.TextureFormat, t.BitsPerPixel = "P8", 8
		return nil
	}
	if id >= uint32(len(vtfformat.Formats)) || vtfformat.Formats[id].Unit == 0 {
		d.unknown(id)
		return nil
	}
	f := vtfformat.Formats[id]
	if f.BC != "" {
		d.block(f.BC)
	} else {
		t.BitsPerPixel = uint32(f.Unit) * 8
	}
	t.TextureFormat = f.Name
	return nil
}

func (d *document) blp() error {
	b, err := d.read(0, 20)
	if err != nil {
		return err
	}
	d.m.Variant = string(b[:4])
	d.w, d.h = le.Uint32(b[12:]), le.Uint32(b[16:])
	t := &d.t
	encoding, alpha := le.Uint32(b[4:]), le.Uint32(b[8:])
	table := 28
	switch d.m.Variant {
	case "BLP1":
	case "BLP2":
		table = 20
		t.NativeFlags["type"] = encoding
		encoding, alpha = uint32(b[8]), uint32(b[9])
		t.NativeFlags["alphaEncoding"], t.NativeFlags["hasMipmaps"] = uint32(b[10]), uint32(b[11])
	default:
		return errHeader
	}
	t.NativeFlags["encoding"], t.NativeFlags["alphaDepth"] = encoding, alpha
	switch encoding {
	case 0:
		t.TextureFormat = "JPEG"
	case 1:
		t.TextureFormat, t.PaletteFormat, t.PaletteCount, t.PaletteEntries = "Paletted", "BGRA8", 1, 256
		if alpha <= 8 {
			t.BitsPerPixel = 8 + alpha
		}
	case 2:
		if name := texturebc.BLPEncoding(b[10], b[9]); name != "" && table == 20 {
			d.block(name)
		} else {
			d.unknown(encoding)
		}
	case 3, 4:
		t.TextureFormat, t.BitsPerPixel = "BGRA", 32
	default:
		d.unknown(encoding)
	}
	b, err = d.read(0, table+128)
	if err != nil {
		return err
	}
	// BLP offsets are independent. Retain the actual dimensions of sparse chains.
	levels := textureinfo.Levels(d.w, d.h, 0, uint32(min(16, bits.Len32(max(d.w, d.h)))))
	for i, level := range levels {
		offset, size := le.Uint32(b[table+i*4:]), le.Uint32(b[table+64+i*4:])
		if size == 0 && i != 0 {
			continue
		}
		if size == 0 || offset < uint32(len(b)) {
			return errHeader
		}
		t.MipmapLevels = append(t.MipmapLevels, level)
	}
	t.MipmapCount = uint32(len(t.MipmapLevels))
	return nil
}
