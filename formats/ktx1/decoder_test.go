package ktx1_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/ktx1"
)

func fixture(order binary.ByteOrder, typ, format, internal, base, w, h uint32, pair string, levels ...[]byte) []byte {
	var keys []byte
	if pair != "" {
		keys = make([]byte, 4+(len(pair)+3)&^3)
		order.PutUint32(keys, uint32(len(pair)))
		copy(keys[4:], pair)
	}
	out := make([]byte, 64)
	copy(out, "\xabKTX 11\xbb\r\n\x1a\n")
	for i, word := range []uint32{0x04030201, typ, 1, format, internal, base, w, h, 0, 0, 1, uint32(len(levels)), uint32(len(keys))} {
		order.PutUint32(out[12+i*4:], word)
	}
	out = append(out, keys...)
	for _, level := range levels {
		var size [4]byte
		order.PutUint32(size[:], uint32(len(level)))
		out = append(out, size[:]...)
		out = append(out, level...)
	}
	return out
}

func TestBaseMipRowPaddingAndOrientation(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		data := fixture(order, 0x1401, 0x80e0, 0x8051, 0x1907, 2, 2, "KTXorientation\x00S=l,T=u\x00",
			[]byte{1, 2, 3, 4, 5, 6, 99, 99, 7, 8, 9, 10, 11, 12, 88, 88}, []byte{42, 43, 44, 0})
		cfg, err := ktx1.DecodeConfig(bytes.NewReader(data[:64]))
		if err != nil || cfg.Width != 2 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
			t.Fatalf("DecodeConfig = %v, %v", cfg, err)
		}
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil || img == nil {
			t.Fatalf("signature decode = %v, %v", img, err)
		}
		if img.Format != "ktx1" || img.Meta["mipmapCount"] != 2 || len(img.Warnings) == 0 {
			t.Fatalf("missing mip metadata: %+v", img)
		}
		for i, want := range []color.NRGBA{{12, 11, 10, 255}, {9, 8, 7, 255}, {6, 5, 4, 255}, {3, 2, 1, 255}} {
			if got := img.At(i%2, i/2); got != want {
				t.Errorf("pixel %d = %v, want %v", i, got, want)
			}
		}
	}
}

func TestUncompressedChannels(t *testing.T) {
	for _, tc := range []struct {
		format, internal, base uint32
		want                   color.NRGBA
	}{
		{0x1903, 0x8229, 0x1903, color.NRGBA{1, 0, 0, 255}},
		{0x8227, 0x822b, 0x8227, color.NRGBA{1, 2, 0, 255}},
		{0x1906, 0x803c, 0x1906, color.NRGBA{0, 0, 0, 1}},
		{0x1909, 0x8040, 0x1909, color.NRGBA{1, 1, 1, 255}},
		{0x190a, 0x8045, 0x190a, color.NRGBA{1, 1, 1, 2}},
		{0x1907, 0x8051, 0x1907, color.NRGBA{1, 2, 3, 255}},
		{0x1908, 0x8c43, 0x1908, color.NRGBA{1, 2, 3, 4}},
		{0x80e1, 0x8058, 0x1908, color.NRGBA{3, 2, 1, 4}},
	} {
		data := fixture(binary.LittleEndian, 0x1401, tc.format, tc.internal, tc.base, 1, 1, "", []byte{1, 2, 3, 4})
		binary.LittleEndian.PutUint32(data[56:], 0) // Stored base with generated mipmaps.
		img, err := ktx1.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%x: %v", tc.format, err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("%x: got %v, want %v", tc.format, got, tc.want)
		}
	}
}

func TestRGBAOwnsFlippedRow(t *testing.T) {
	data := fixture(binary.LittleEndian, 0x1401, 0x1908, 0x8058, 0x1908, 3, 1,
		"KTXorientation\x00S=l,T=d", []byte{1, 2, 3, 0, 4, 5, 6, 128, 7, 8, 9, 255})
	img, err := (ktx1.Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	for x, want := range []color.NRGBA{{7, 8, 9, 255}, {4, 5, 6, 128}, {1, 2, 3, 0}} {
		if got := img.At(x, 0); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestBlockFormats(t *testing.T) {
	for _, tc := range []struct {
		internal, base uint32
		block          string
		want           color.NRGBA
	}{
		{0x83f0, 0x1907, "0000ffffffffffff", color.NRGBA{0, 0, 0, 255}},
		{0x83f1, 0x1908, "0000ffffffffffff", color.NRGBA{}},
		{0x83f2, 0x1908, "730000000000000000f8000000000000", color.NRGBA{255, 0, 0, 51}},
		{0x83f3, 0x1908, "d25008000000000000f8000000000000", color.NRGBA{255, 0, 0, 210}},
		{0x8dbb, 0x1903, "d250080000000000", color.NRGBA{210, 0, 0, 255}},
		{0x8dbd, 0x8227, "d2500800000000002d0d080000000000", color.NRGBA{210, 45, 0, 255}},
		{0x8c70, 0x1909, "d250080000000000", color.NRGBA{210, 210, 210, 255}},
		{0x8c71, 0x1909, "8100080000000000", color.NRGBA{0, 0, 0, 255}},
		{0x8c72, 0x190a, "d2500800000000002d0d080000000000", color.NRGBA{210, 210, 210, 45}},
		{0x8837, 0x190a, "d2500800000000002d0d080000000000", color.NRGBA{210, 210, 210, 45}},
		{0x8c73, 0x190a, "00000800000000007f00080000000000", color.NRGBA{128, 128, 128, 255}},
		{0x87f9, 0x1907, "d250080000000000", color.NRGBA{210, 0, 0, 255}},
		{0x87fa, 0x1907, "d2500800000000002d0d080000000000", color.NRGBA{210, 45, 0, 255}},
		{0x8e8d, 0x1908, "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}},
	} {
		block, err := hex.DecodeString(tc.block)
		if err != nil {
			t.Fatal(err)
		}
		data := fixture(binary.BigEndian, 0, 0, tc.internal, tc.base, 1, 3, "", block)
		img, err := ktx1.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%x: %v", tc.internal, err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("%x: got %v, want %v", tc.internal, got, tc.want)
		}
	}
}

func TestBC6HNative(t *testing.T) {
	for _, tc := range []struct {
		format uint32
		block  string
		want   [3]uint16
	}{
		{0x8e8f, "038000c0fb5f427c1132547698badcfe", [3]uint16{0, 0x002e, 0x3a2f}},
		{0x8e8e, "83d000f8e5eb7fc81032547698badcfe", [3]uint16{0xdc27, 0x005d, 0xbf17}},
	} {
		block, err := hex.DecodeString(tc.block)
		if err != nil {
			t.Fatal(err)
		}
		data := fixture(binary.LittleEndian, 0, 0, tc.format, 0x1907, 1, 1, "", block)
		img, err := (ktx1.Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		hdr, ok := img.Image.(*ktx1.FloatImage)
		if !ok || [3]uint16(hdr.Pix) != tc.want {
			t.Fatalf("unexpected native sample: %+v", img.Image)
		}
	}
}

func TestInvalidLayouts(t *testing.T) {
	good := fixture(binary.LittleEndian, 0x1401, 0x1908, 0x8058, 0x1908, 2, 1, "", make([]byte, 8), make([]byte, 4))
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"endianness", 12, 0}, {"type size", 20, 4}, {"internal format", 28, 0xffff}, {"base format", 32, 0xffff},
		{"volume", 44, 2}, {"array", 48, 2}, {"cubemap", 52, 6}, {"too many levels", 56, 3}, {"metadata alignment", 60, 2},
		{"missing mip", 76, 7}, {"bad base size", 64, 4}, {"undersized tail", 76, 8}, {"huge dimensions", 36, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(good)
			binary.LittleEndian.PutUint32(data[tc.offset:], tc.value)
			if _, err := (ktx1.Decoder{}).Decode(data); err == nil {
				t.Fatal("accepted invalid texture")
			}
		})
	}
	for i := range len(good) {
		if _, err := (ktx1.Decoder{}).Decode(good[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	for _, pair := range []string{"KTXorientation\x00S=x,T=d", "unterminated", "\x00empty key"} {
		data := fixture(binary.LittleEndian, 0x1401, 0x1908, 0x8058, 0x1908, 1, 1, pair, make([]byte, 4))
		if _, err := (ktx1.Decoder{}).Decode(data); err == nil {
			t.Fatalf("accepted bad key %q", pair)
		}
	}
}

func TestPackedUnsignedShorts(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, tc := range []struct {
			typ, external, internal uint32
			word                    uint16
			want                    color.NRGBA
		}{
			{0x8363, 0x1907, 0x8d62, 0xf81f, color.NRGBA{255, 0, 255, 255}},
			{0x8033, 0x1908, 0x8056, 0xe349, color.NRGBA{238, 51, 68, 153}},
			{0x8034, 0x1908, 0x8057, 0x07c1, color.NRGBA{0, 255, 0, 255}},
		} {
			pixels := []byte{0, 0, 0xde, 0xad, 0, 0, 0xbe, 0xef}
			order.PutUint16(pixels[4:], tc.word)
			data := fixture(order, tc.typ, tc.external, tc.internal, tc.external, 1, 2, "", pixels)
			order.PutUint32(data[20:], 2)
			img, err := ktx1.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("%v %#x: %v", order, tc.typ, err)
			}
			if got := img.At(0, 1); got != tc.want {
				t.Errorf("%v %#x: got %v, want %v", order, tc.typ, got, tc.want)
			}
			// A zero packed alpha bit must remain transparent.
			if tc.typ == 0x8034 && img.At(0, 0) != (color.NRGBA{}) {
				t.Errorf("RGB5_A1 cleared alpha = %v", img.At(0, 0))
			}
		}
	}
}

func TestPVRTC1Formats(t *testing.T) {
	// Bottom-right RGBA values independently decoded by Imagination's Native SDK.
	for _, tc := range []struct {
		id, base uint32
		size     int
		srgb     bool
		want     color.NRGBA
	}{
		{0x8c00, 0x1907, 256, false, color.NRGBA{131, 128, 159, 255}},
		{0x8c01, 0x1907, 128, false, color.NRGBA{167, 68, 171, 255}},
		{0x8c02, 0x1908, 256, false, color.NRGBA{131, 128, 159, 230}},
		{0x8c03, 0x1908, 128, false, color.NRGBA{167, 68, 171, 210}},
		{0x8a54, 0x1907, 128, true, color.NRGBA{167, 68, 171, 255}},
		{0x8a55, 0x1907, 256, true, color.NRGBA{131, 128, 159, 255}},
		{0x8a56, 0x1908, 128, true, color.NRGBA{167, 68, 171, 210}},
		{0x8a57, 0x1908, 256, true, color.NRGBA{131, 128, 159, 230}},
	} {
		raw := make([]byte, tc.size)
		for i := range raw {
			raw[i] = byte(17 + 37*i)
		}
		data := fixture(binary.BigEndian, 0, 0, tc.id, tc.base, 32, 16, "KTXorientation\x00S=l,T=u\x00", raw)
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil {
			t.Fatalf("%#x: %v", tc.id, err)
		}
		if got := img.At(0, 0); got != tc.want || img.Meta["sRGB"] != tc.srgb {
			t.Errorf("%#x: pixel %v, sRGB %v", tc.id, got, img.Meta["sRGB"])
		}
	}
	// A 1x1 level occupies four words, even in a 2bpp texture.
	tiny := make([]byte, 32)
	if _, err := ktx1.Decode(bytes.NewReader(fixture(binary.LittleEndian, 0, 0, 0x8c03, 0x1908, 2, 1, "", tiny, tiny))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{
		fixture(binary.LittleEndian, 0, 0, 0x8c03, 0x1908, 2, 1, "", tiny, tiny[:8]),
		fixture(binary.LittleEndian, 0, 0, 0x8c03, 0x1908, 3, 1, "", tiny),
	} {
		if _, err := ktx1.Decode(bytes.NewReader(data)); err == nil {
			t.Error("accepted invalid PVRTC1 dimensions or mip length")
		}
	}
}

func TestPVRTC2Formats(t *testing.T) {
	// Opaque green in endpoint A. The 7x3 base occupies one or two words,
	// depending on the bitrate. Its 3x1 mip always fits a single word.
	word := []byte{0, 0, 0, 0, 0xe0, 0x03, 0, 0x80}
	for _, tc := range []struct {
		id    uint32
		words int
		srgb  bool
	}{
		{0x9137, 1, false}, {0x9138, 2, false}, {0x93f0, 1, true}, {0x93f1, 2, true},
	} {
		data := fixture(binary.BigEndian, 0, 0, tc.id, 0x1908, 7, 3, "", bytes.Repeat(word, tc.words), word)
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(6, 2); got != (color.NRGBA{G: 255, A: 255}) || img.Meta["sRGB"] != tc.srgb {
			t.Errorf("%#x: pixel %v, sRGB %v", tc.id, got, img.Meta["sRGB"])
		}
		if _, err := ktx1.Decode(bytes.NewReader(data[:len(data)-1])); err == nil {
			t.Error("accepted a truncated mip")
		}
	}
}

func TestETCAndEAC(t *testing.T) {
	rgb := []byte{0xf0, 0, 0, 0, 0, 0, 0, 0}
	punch := []byte{0, 0, 0, 0, 255, 255, 0, 0}
	rgba := append([]byte{85, 0, 0, 0, 0, 0, 0, 0}, rgb...)
	high := []byte{127, 0xf0, 255, 255, 255, 255, 255, 255}
	low := []byte{0x81, 0xf0, 0, 0, 0, 0, 0, 0}
	red := color.NRGBA{255, 2, 2, 255}
	for _, tc := range []struct {
		id, base uint32
		block    []byte
		want     color.NRGBA
		srgb     bool
	}{
		{0x8d64, 0x1907, rgb, red, false},
		{0x9274, 0x1907, rgb, red, false}, {0x9275, 0x1907, rgb, red, true},
		{0x9276, 0x1908, punch, color.NRGBA{}, false}, {0x9277, 0x1908, punch, color.NRGBA{}, true},
		{0x9278, 0x1908, rgba, color.NRGBA{255, 2, 2, 85}, false}, {0x9279, 0x1908, rgba, color.NRGBA{255, 2, 2, 85}, true},
		{0x9270, 0x1903, high, color.NRGBA{255, 0, 0, 255}, false},
		{0x9271, 0x1903, low, color.NRGBA{A: 255}, false},
		{0x9272, 0x8227, bytes.Repeat(high, 2), color.NRGBA{255, 255, 0, 255}, false},
		{0x9273, 0x8227, append(bytes.Clone(low), high...), color.NRGBA{0, 255, 0, 255}, false},
	} {
		data := fixture(binary.BigEndian, 0, 0, tc.id, tc.base, 7, 3,
			"KTXorientation\x00S=l,T=u\x00", bytes.Repeat(tc.block, 2), tc.block)
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil {
			t.Fatalf("format %#x: %v", tc.id, err)
		}
		if img.At(2, 0) != tc.want || img.Meta["sRGB"] != tc.srgb {
			t.Errorf("format %#x: got %v, sRGB %v", tc.id, img.At(2, 0), img.Meta["sRGB"])
		}
		if tc.id == 0x9274 && img.Meta["pixelFormat"] != "ETC2_RGB" {
			t.Errorf("format %#x: pixelFormat %v", tc.id, img.Meta["pixelFormat"])
		}
		binary.BigEndian.PutUint32(data[24:], tc.base)
		if _, err := ktx1.DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Errorf("format %#x accepted nonzero glFormat", tc.id)
		}
	}
}

func TestASTCFootprints(t *testing.T) {
	dims := [][2]int{{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12}}
	// Two rows of differently colored void-extent blocks, clipped on both axes.
	block := []byte{0xfc, 0xfd, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0, 255, 255}
	var raw []byte
	for n := range 6 {
		block[8], block[9] = byte(n*40), byte(n*40)
		raw = append(raw, block...)
	}
	for i, dim := range dims {
		w, h := 2*dim[0]+1, dim[1]+1
		for _, start := range []uint32{0x93b0, 0x93d0} {
			id := start + uint32(i)
			data := fixture(binary.LittleEndian, 0, 0, id, 0x1908, uint32(w), uint32(h), "KTXorientation\x00S=l,T=u\x00", raw, block)
			img, err := picsetgo.DecodeBySignature(data)
			if err != nil {
				t.Fatalf("format %#x: %v", id, err)
			}
			if img.Meta["sRGB"] != (start == 0x93d0) || img.Meta["mipmapCount"] != 2 {
				t.Fatalf("format %#x: metadata %v", id, img.Meta)
			}
			for y := range h {
				for x := range w {
					b := (w-1-x)/dim[0] + 3*((h-1-y)/dim[1])
					if got := img.At(x, y); got != (color.NRGBA{R: byte(40 * b), A: 255}) {
						t.Fatalf("format %#x at (%d,%d): %v", id, x, y, got)
					}
				}
			}
			if _, err := ktx1.Decode(bytes.NewReader(data[:len(data)-1])); err == nil {
				t.Errorf("format %#x accepted truncated mip", id)
			}
		}
	}
}
