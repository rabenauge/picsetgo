package texture

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/texturemobile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

func (d *document) pvr() error {
	b, err := d.read(0, 4)
	if err != nil {
		return err
	}
	var order binary.ByteOrder = le
	switch string(b) {
	case "PVRT", "GBIX":
		return d.sega()
	case "\x03RVP", "\x00\x00\x004":
		order = be
		d.t.ByteOrder = "big"
	case "PVR\x03", "4\x00\x00\x00":
	default:
		return errHeader
	}
	b, err = d.read(0, 52)
	if err != nil {
		return err
	}
	word := func(n int) uint32 { return order.Uint32(b[n:]) }
	if word(0) == 52 {
		if word(44) != 0x21525650 {
			return errHeader
		}
		return d.legacyPVR(word)
	}
	d.m.Variant = "PVR v3"
	d.w, d.h = word(28), word(24)
	t := &d.t
	t.Depth, t.ArraySize, t.FaceCount, t.MipmapCount = word(32), word(36), word(40), word(44)
	if t.Depth == 0 || t.ArraySize == 0 || (t.FaceCount != 1 && t.FaceCount != 6) {
		return errHeader
	}
	t.IsArray = t.ArraySize > 1
	t.SRGB = word(16) == 1
	if word(4)&2 != 0 {
		t.AlphaMode = "Premultiplied"
	}
	t.NativeFlags = map[string]uint32{"flags": word(4), "colorSpace": word(16), "channelType": word(20)}
	id := order.Uint64(b[8:])
	if id>>32 != 0 {
		for i := range 4 {
			ch, n := byte(id>>(8*i)), byte(id>>(32+8*i))
			if n == 0 {
				continue
			}
			if ch < 32 || ch > 126 {
				return errHeader
			}
			t.TextureFormat += fmt.Sprintf("%c%d", ch, n)
			t.BitsPerPixel += uint32(n)
		}
	} else {
		d.powerFormat(uint32(id), word(20))
	}
	if word(48) > maxPrefix {
		return fmt.Errorf("%w: PVR metadata limit", metadata.ErrUnsupported)
	}
	if word(48) == 0 {
		return nil
	}
	data, err := d.read(52, int(word(48)))
	if err != nil {
		return err
	}
	for len(data) > 0 {
		if len(data) < 12 || len(d.m.Native) >= maxPVRBlocks {
			return errHeader
		}
		n := order.Uint32(data[8:])
		if n > uint32(len(data)-12) {
			return errHeader
		}
		fourCC, id := order.Uint32(data), order.Uint32(data[4:])
		key := fmt.Sprintf("%08x:%d", fourCC, id)
		value := data[12 : 12+n : 12+n]
		d.pvrBlocks = append(d.pvrBlocks, PVRBlock{FourCC: fourCC, Key: id, Data: value})
		d.m.Native = append(d.m.Native, metadata.NativeBlock{Standard: "PVR", Name: key, Data: value})
		text := strings.TrimSuffix(string(value), "\x00")
		if utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool { return r < 32 }) {
			if t.KeyValueMetadata == nil {
				t.KeyValueMetadata = make(map[string][]string)
			}
			t.KeyValueMetadata[key] = append(t.KeyValueMetadata[key], text)
		}
		data = data[12+n:]
	}
	return nil
}

func (d *document) powerFormat(id, channel uint32) {
	t := &d.t
	t.NativeFlags["pixelFormat"] = id
	switch {
	case id < 6:
		textureinfo.PVRTC(t, 1+int(id/4), []int{2, 2, 4, 4, 2, 4}[id])
	case id == 6:
		textureinfo.Mobile(t, texturemobile.ETC1)
	case id >= 7 && id <= 11:
		d.block(fmt.Sprintf("DXT%d", id-6))
	case id == 12 || id == 13:
		suffix := "UNORM"
		if channel == 1 || channel == 9 {
			suffix = "SNORM"
		}
		d.block(fmt.Sprintf("BC%d_%s", id-8, suffix))
	case id == 14:
		name := "BC6H"
		if channel == 12 {
			name += "_SF16"
		} else if channel == 13 {
			name += "_UF16"
		}
		d.block(name)
	case id == 15:
		d.block("BC7")
	case id >= 22 && id <= 26:
		f := []texturemobile.Format{texturemobile.ETC2RGB, texturemobile.ETC2RGBA, texturemobile.ETC2A1, texturemobile.EACR, texturemobile.EACRG}[id-22]
		if id >= 25 && (channel == 1 || channel == 5 || channel == 9) {
			f++
		}
		textureinfo.Mobile(t, f)
	case id >= 27 && id <= 40:
		textureinfo.Mobile(t, texturemobile.ASTC4x4+texturemobile.Format(id-27))
	case id >= 41 && id <= 50:
		size := astc3D[id-41]
		t.TextureFormat = fmt.Sprintf("ASTC_%dx%dx%d", size[0], size[1], size[2])
		textureinfo.Block(t, "ASTC", int(size[0]), int(size[1]), 16)
		t.BlockDepth = uint16(size[2])
	default:
		d.unknown(id)
	}
}

func (d *document) legacyPVR(word func(int) uint32) error {
	d.m.Variant = "PVR v2"
	d.w, d.h = word(8), word(4)
	t := &d.t
	flags := word(16)
	t.NativeFlags = map[string]uint32{"flags": flags, "surfaces": word(48)}
	t.MipmapCount = word(12) + 1
	surfaces := max(1, word(48))
	if flags&0x1000 != 0 {
		t.FaceCount = 6
		if surfaces%6 == 0 {
			t.ArraySize = surfaces / 6
		}
	} else if flags&0x4000 != 0 {
		t.Depth = surfaces
		t.Type = "3D"
	} else {
		t.ArraySize = surfaces
	}
	t.IsArray = t.ArraySize > 1
	id := flags & 255
	switch id {
	case 0x0c, 0x18:
		textureinfo.PVRTC(t, 1, 2)
	case 0x0d, 0x19:
		textureinfo.PVRTC(t, 1, 4)
	case 0x1c:
		textureinfo.PVRTC(t, 2, 4)
	case 0x1d:
		textureinfo.PVRTC(t, 2, 2)
	case 0x20, 0x21, 0x22, 0x23, 0x24:
		d.block(fmt.Sprintf("DXT%d", id-0x1f))
	case 0x36:
		textureinfo.Mobile(t, texturemobile.ETC1)
	default:
		if id >= 0x80 && id <= 0x89 {
			suffix := "UNORM"
			if id%2 != 0 {
				if id <= 0x85 {
					t.SRGB = true
					suffix = "UNORM_SRGB"
				} else {
					suffix = "SNORM"
				}
			}
			d.block(fmt.Sprintf("BC%d_%s", 1+(id-0x80)/2, suffix))
		} else {
			t.TextureFormat = map[uint32]string{0: "ARGB4444", 1: "ARGB1555", 2: "RGB565", 3: "RGB555", 4: "RGB888", 5: "ARGB8888", 6: "ARGB8332", 7: "L8", 8: "LA88", 16: "RGBA4444", 17: "RGBA5551", 18: "RGBA8888", 19: "RGB565", 20: "RGB555", 21: "RGB888", 22: "L8", 23: "LA88", 26: "BGRA8888", 27: "A8"}[id]
			if t.TextureFormat == "" {
				d.unknown(id)
			}
			if word(24) <= 256 {
				t.BitsPerPixel = word(24)
			}
		}
	}
	return nil
}
