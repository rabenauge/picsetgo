package texture

import (
	"fmt"

	"github.com/rabenauge/picsetgo/internal/basiscodec"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// The 3D footprints follow Arm's astcenc is_legal_3d_block_size table.
var astc3D = [][3]byte{{3, 3, 3}, {4, 3, 3}, {4, 4, 3}, {4, 4, 4}, {5, 4, 4}, {5, 5, 4}, {5, 5, 5}, {6, 5, 5}, {6, 6, 5}, {6, 6, 6}}

func (d *document) astc() error {
	b, err := d.read(0, 16)
	if err != nil {
		return err
	}
	if string(b[:4]) != "\x13\xab\xa1\x5c" || u24(b[13:]) == 0 {
		return errHeader
	}
	d.w, d.h = u24(b[7:]), u24(b[10:])
	t := &d.t
	if b[6] == 1 {
		f := texturemobile.ASTCFootprint(int(b[4]), int(b[5]))
		if f == 0 {
			return errHeader
		}
		textureinfo.Mobile(t, f)
		if u24(b[13:]) > 1 {
			t.Depth = u24(b[13:])
		}
		return nil
	}
	for _, size := range astc3D {
		if size == [3]byte(b[4:7]) {
			t.Type, t.Depth = "3D", u24(b[13:])
			t.TextureFormat = fmt.Sprintf("ASTC_%dx%dx%d", b[4], b[5], b[6])
			textureinfo.Block(t, "ASTC", int(b[4]), int(b[5]), 16)
			t.BlockDepth = uint16(b[6])
			return nil
		}
	}
	return errHeader
}

func (d *document) pkm() error {
	b, err := d.read(0, 16)
	if err != nil {
		return err
	}
	d.m.Variant = string(b[:6])
	if d.m.Variant != "PKM 10" && d.m.Variant != "PKM 20" {
		return errHeader
	}
	d.w, d.h = big16(b[12:]), big16(b[14:])
	if big16(b[8:]) != (d.w+3)&^3 || big16(b[10:]) != (d.h+3)&^3 {
		return errHeader
	}
	id := big16(b[6:])
	d.t.ByteOrder = "big"
	d.t.NativeFlags["format"] = id
	f := texturemobile.PKM(id)
	if f == 0 || b[4] == '1' && id != 0 {
		d.unknown(id)
		return nil
	}
	textureinfo.Mobile(&d.t, f)
	d.t.SRGB = id >= 9
	return nil
}

// Basis v0x13 stores 23-byte slice records. Describe the first image's
// mip chain, which may differ from other images in a 2D collection.
func (d *document) basis() error {
	b, err := d.read(0, 77)
	if err != nil {
		return err
	}
	if string(b[:6]) != "sB\x13\x00\x4d\x00" {
		return errHeader
	}
	if le.Uint16(b[6:]) != basiscodec.Checksum(b[8:]) {
		return fmt.Errorf("invalid Basis header checksum")
	}
	n, count, flags := u24(b[14:]), u24(b[17:]), u16(b[21:])
	start := int64(le.Uint32(b[65:]))
	if count == 0 || n < count || start < 77 || start+23*int64(n) > 77+int64(le.Uint32(b[8:])) {
		return errHeader
	}
	t := &d.t
	t.TextureCount, t.SRGB = count, flags&16 != 0
	t.NativeFlags = map[string]uint32{"flags": flags, "textureType": uint32(b[23]), "format": uint32(b[20])}
	switch b[23] {
	case 1:
		t.IsArray, t.ArraySize = true, count
	case 2:
		if count%6 != 0 {
			return errHeader
		}
		t.FaceCount, t.IsArray, t.ArraySize = 6, true, count/6
	case 4:
		t.Type, t.Depth = "3D", count
	}
	switch b[20] {
	case 0:
		t.TextureFormat, t.GPUCompression = "ETC1S", "ETC1S"
		t.BlockWidth, t.BlockHeight, t.BlockDepth = 4, 4, 1
	case 1, 2:
		t.TextureFormat = "UASTC"
		if b[20] == 2 {
			t.TextureFormat = "UASTC_HDR_4x4"
		}
		textureinfo.Block(t, "UASTC", 4, 4, 16)
	case 3:
		textureinfo.Mobile(t, texturemobile.ASTC6x6)
		t.TextureFormat = "ASTC_HDR_6x6"
	case 4:
		t.TextureFormat = "UASTC_HDR_6x6_INTERMEDIATE"
		t.GPUCompression = "UASTC"
	default:
		d.unknown(uint32(b[20]))
	}
	levels := 0
	// At most 16 mip levels and two planes can belong to the first image.
	for i := range min(n, 33) {
		s, err := d.read(start+23*int64(i), 23)
		if err != nil {
			return err
		}
		if u24(s) != 0 {
			if i == 0 || count == 1 {
				return errHeader
			}
			break
		}
		level := int(s[3])
		if level >= 16 || level > levels || i >= 32 {
			return errHeader
		}
		if i == 0 {
			d.w, d.h = u16(s[5:]), u16(s[7:])
		}
		if u16(s[5:]) != max(1, d.w>>level) || u16(s[7:]) != max(1, d.h>>level) {
			return errHeader
		}
		levels = max(levels, level+1)
	}
	t.MipmapCount = uint32(levels)
	return nil
}
