package gvr

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

func texture(format, flags byte, w, h uint16, body []byte) []byte {
	b := make([]byte, 16+len(body))
	copy(b, "GVRT")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(body)+8))
	b[10], b[11] = flags, format
	binary.BigEndian.PutUint16(b[12:], w)
	binary.BigEndian.PutUint16(b[14:], h)
	copy(b[16:], body)
	return b
}

func withIndex(magic string, n int, b []byte) []byte {
	header := make([]byte, 8+n)
	copy(header, magic)
	binary.LittleEndian.PutUint32(header[4:], uint32(n))
	binary.BigEndian.PutUint32(header[8:], 0x12345678)
	return append(header, b...)
}

func TestGlobalIndexAndConfig(t *testing.T) {
	base := texture(4, 0, 7, 3, make([]byte, 64))
	for _, data := range [][]byte{base, withIndex("GBIX", 4, base), withIndex("GCIX", 8, base)} {
		d := Decoder{}
		if !d.MatchSignature(data) || d.MatchSignature(data[:3]) {
			t.Fatal("incorrect GVR signature match")
		}
		r := bytes.NewReader(data)
		config, err := DecodeConfig(r)
		if err != nil || config.Width != 7 || config.Height != 3 || r.Len() != 64 {
			t.Fatalf("config=%v, err=%v, remaining=%d", config, err, r.Len())
		}
		result, err := d.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) != len(base) && result.Meta["globalIndex"] != uint32(0x12345678) {
			t.Errorf("incorrect global index: %v", result.Meta)
		}
	}
	for _, data := range [][]byte{[]byte("GBIX"), []byte("GVPL"), withIndex("GCIX", 8, []byte("PVRT")), withIndex("GBIX", 4, []byte("XVRT"))} {
		if (Decoder{}).MatchSignature(data) {
			t.Errorf("claimed unrelated file %x", data)
		}
	}
}

func TestDirectPixels(t *testing.T) {
	for _, tc := range []struct {
		name   string
		format byte
		first  []byte
		want   color.NRGBA
	}{
		{"I4", 0, []byte{0x80}, color.NRGBA{136, 136, 136, 255}},
		{"I8", 1, []byte{0x21}, color.NRGBA{33, 33, 33, 255}},
		{"IA4", 2, []byte{0x42}, color.NRGBA{34, 34, 34, 68}},
		{"IA8", 3, []byte{0x42, 0x21}, color.NRGBA{33, 33, 33, 66}},
		{"RGB565", 4, []byte{0x07, 0xe0}, color.NRGBA{0, 255, 0, 255}},
		{"RGB5A3", 5, []byte{0x4f, 0x21}, color.NRGBA{255, 34, 17, 146}},
		{"RGBA8", 6, []byte{0x21, 0x43}, color.NRGBA{67, 101, 135, 33}},
		{"CMPR", 14, []byte{0xf8, 0x00, 0x00, 0x1f, 0x40}, color.NRGBA{0, 0, 255, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := make([]byte, 64)
			copy(body, tc.first)
			body[32], body[33] = 0x65, 0x87
			img, err := Decode(bytes.NewReader(texture(tc.format, 0, 1, 1, body)))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tc.want {
				t.Errorf("pixel=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestEmbeddedPaletteAndBaseMip(t *testing.T) {
	for _, tc := range []struct {
		format, flags, indexByte byte
		entries                  int
		entry                    uint16
		want                     color.NRGBA
	}{
		{8, 0x09, 0x10, 16, 0x4011, color.NRGBA{17, 17, 17, 64}},
		{9, 0x29, 1, 256, 0xffff, color.NRGBA{255, 255, 255, 255}},
	} {
		pal := make([]byte, 2*tc.entries)
		binary.BigEndian.PutUint16(pal[2:], tc.entry)
		baseAndMips := make([]byte, 32*4)
		baseAndMips[0] = tc.indexByte
		data := texture(tc.format, tc.flags, 4, 4, append(pal, baseAndMips...))
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("pixel=%v, want %v", got, tc.want)
		}
		if img.Meta["hasMipmaps"] != true || img.Meta["paletteEntries"] != tc.entries {
			t.Errorf("metadata=%v", img.Meta)
		}
	}
}

func palette(format byte, count int) []byte {
	b := make([]byte, 16+count*2)
	copy(b, "GVPL")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	b[9] = format
	binary.BigEndian.PutUint16(b[14:], uint16(count))
	return b
}

func TestExternalPalette(t *testing.T) {
	body := make([]byte, 32)
	body[0] = 0x10
	tex := texture(8, 2, 2, 1, body)
	pal := palette(1, 48) // Three 16-color banks, use the first one.
	pal[18], pal[19] = 0xf8, 0x00
	if _, err := (Decoder{}).Decode(tex); err == nil {
		t.Fatal("missing GVP accepted")
	}
	img, err := DecodeWithPalette(bytes.NewReader(tex), bytes.NewReader(pal))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("external RGB565 pixel=%v", got)
	}
	short := palette(1, 1)
	if _, err := (Decoder{}).DecodeWithPalette(tex, short); err == nil {
		t.Fatal("out-of-range palette index accepted")
	}
	for _, bad := range [][]byte{nil, {}, pal[:10], pal[:len(pal)-1], texture(1, 0, 1, 1, body), palette(7, 16), palette(1, 0)} {
		if _, err := (Decoder{}).DecodeWithPalette(tex, bad); err == nil {
			t.Fatal("invalid external palette accepted")
		}
	}
}

func TestMalformedTexture(t *testing.T) {
	valid := texture(4, 0, 1, 1, make([]byte, 32))
	shortChunk := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(shortChunk[4:], 8)
	hugeChunk := bytes.Clone(valid)
	binary.LittleEndian.PutUint32(hugeChunk[4:], 0xffffffff)
	for _, data := range [][]byte{
		nil, valid[:15], valid[:len(valid)-1], shortChunk, hugeChunk,
		texture(8, 8, 1, 1, make([]byte, 32)), texture(9, 0x38, 1, 1, make([]byte, 544)),
		texture(8, 0x0a, 1, 1, make([]byte, 64)), texture(10, 8, 1, 1, nil),
		texture(4, 0, 0, 1, nil), texture(4, 0, 65535, 65535, nil),
		withIndex("GBIX", 8, valid)[:10],
	} {
		if _, err := (Decoder{}).Decode(data); err == nil {
			t.Errorf("accepted invalid texture of %d bytes", len(data))
		}
	}
}
