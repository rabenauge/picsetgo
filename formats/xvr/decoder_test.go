package xvr

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

var le = binary.LittleEndian

func xvrt(format uint32, w, h int, pixels []byte) []byte {
	header := make([]byte, 64)
	copy(header, "XVRT")
	le.PutUint32(header[4:], uint32(56+len(pixels)))
	le.PutUint32(header[8:], 2)
	le.PutUint32(header[12:], format)
	le.PutUint32(header[16:], 1700009)
	le.PutUint16(header[20:], uint16(w))
	le.PutUint16(header[22:], uint16(h))
	le.PutUint32(header[24:], uint32(len(pixels)))
	return append(header, pixels...)
}

func pvrt(pixel, layout byte, w, h int, pixels []byte) []byte {
	header := make([]byte, 16)
	copy(header, "PVRT")
	le.PutUint32(header[4:], uint32(8+len(pixels)))
	header[8], header[9] = pixel, layout
	le.PutUint16(header[12:], uint16(w))
	le.PutUint16(header[14:], uint16(h))
	return append(header, pixels...)
}

func indexChunk(magic string, n int, texture []byte) []byte {
	b := make([]byte, 8+n)
	copy(b, magic)
	le.PutUint32(b[4:], uint32(n))
	le.PutUint32(b[8:], 123)
	return append(b, texture...)
}

func TestMatchRequiresXboxTexture(t *testing.T) {
	d := Decoder{}
	a := xvrt(6, 4, 4, make([]byte, 8))
	b := pvrt(0, 0x73, 4, 4, make([]byte, 8))
	for _, data := range [][]byte{a, b, indexChunk("GBIX", 8, b), indexChunk("GBIX", 4, a)} {
		if !d.Match(data) {
			t.Fatalf("no match for %x", data[:16])
		}
	}
	for _, data := range [][]byte{[]byte("GBIX"), []byte("PVRT"), indexChunk("GCIX", 8, []byte("GVRT")), indexChunk("GBIX", 4, pvrt(1, 0x09, 4, 4, nil)), pvrt(9, 0x61, 4, 4, nil)} {
		if d.Match(data) {
			t.Fatalf("false match for %x", data)
		}
	}
}

func TestXVRTColors(t *testing.T) {
	for _, tt := range []struct {
		id   uint32
		data []byte
		want color.NRGBA
	}{
		{1, []byte{17, 34, 51, 68}, color.NRGBA{51, 34, 17, 68}},
		{11, []byte{17, 34, 51, 68}, color.NRGBA{51, 34, 17, 68}},
		{2, []byte{0xe0, 0x07}, color.NRGBA{0, 255, 0, 255}},
		{3, []byte{0x1f, 0}, color.NRGBA{0, 0, 255, 0}},
		{14, []byte{0x2f, 0x81}, color.NRGBA{17, 34, 255, 136}},
		{18, []byte{0x1f, 0}, color.NRGBA{0, 0, 255, 255}},
		{19, []byte{17, 34, 51, 0}, color.NRGBA{51, 34, 17, 255}},
	} {
		data := xvrt(tt.id, 1, 1, tt.data)
		config, err := DecodeConfig(bytes.NewReader(data[:64]))
		if err != nil || config.Width != 1 || config.Height != 1 {
			t.Fatalf("format %d config %v, %v", tt.id, config, err)
		}
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tt.want {
			t.Errorf("format %d pixel = %v, want %v", tt.id, got, tt.want)
		}
		if img.Meta["globalIndex"] != uint32(1700009) {
			t.Fatalf("global index %v", img.Meta["globalIndex"])
		}
	}
}

func TestBlockOrderMipsAndAlpha(t *testing.T) {
	red := []byte{0, 0xf8, 0, 0, 0, 0, 0, 0}
	blue := []byte{0x1f, 0, 0, 0, 0, 0, 0, 0}
	for _, tc := range []struct {
		id     uint32
		layout byte
		alpha  []byte
		a      byte
	}{
		{6, 0x74, nil, 255},
		{7, 0x78, bytes.Repeat([]byte{0x55}, 8), 85},
		{9, 0x7c, []byte{25, 5, 0, 0, 0, 0, 0, 0}, 25},
	} {
		var d []byte
		for _, b := range [][]byte{red, blue, blue} {
			d = append(d, tc.alpha...)
			d = append(d, b...)
		}
		native := xvrt(tc.id, 5, 3, d)
		le.PutUint32(native[8:], 3)
		for _, data := range [][]byte{native, pvrt(0, tc.layout, 5, 3, d)} {
			img, err := Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 2); got != (color.NRGBA{255, 0, 0, tc.a}) {
				t.Fatalf("first block: %v", got)
			}
			if got := img.At(4, 2); got != (color.NRGBA{0, 0, 255, tc.a}) {
				t.Fatalf("clipped block: %v", got)
			}
		}
	}
}

func TestXboxRectangularPixelOrder(t *testing.T) {
	for _, tc := range []struct {
		layout byte
		w, h   int
		order  []byte
	}{
		{0x70, 4, 2, []byte{0, 1, 4, 5, 2, 3, 6, 7}},
		{0x71, 2, 4, []byte{0, 1, 2, 3, 4, 5, 6, 7}},
		{0x72, 4, 2, []byte{0, 1, 2, 3, 4, 5, 6, 7}},
	} {
		var pixels []byte
		for _, i := range tc.order {
			pixels = append(pixels, 0, 0, i, 255)
		}
		if tc.layout == 0x71 {
			pixels = append(pixels, make([]byte, 12)...)
		}
		data := indexChunk("GBIX", 8, pvrt(6, tc.layout, tc.w, tc.h, pixels))
		cfg, err := DecodeConfig(bytes.NewReader(data[:32]))
		if err != nil || cfg.Width != tc.w || cfg.Height != tc.h {
			t.Fatalf("config %v %v", cfg, err)
		}
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		for i := range tc.w * tc.h {
			if got := img.At(i%tc.w, i/tc.w); got != (color.NRGBA{byte(i), 0, 0, 255}) {
				t.Fatalf("layout %x pixel %d = %v", tc.layout, i, got)
			}
		}
	}
}

func TestRejectMalformed(t *testing.T) {
	a := xvrt(1, 1, 1, make([]byte, 4))
	oversize := bytes.Clone(a)
	le.PutUint32(oversize[4:], 0xffffffff)
	crossesChunk := bytes.Clone(a)
	le.PutUint32(crossesChunk[4:], 56)
	for _, data := range [][]byte{a[:63], a[:len(a)-1], oversize, crossesChunk, xvrt(100, 1, 1, nil), xvrt(6, 65535, 65535, nil), xvrt(1, 0, 1, nil), pvrt(6, 0x70, 3, 4, make([]byte, 48)), pvrt(2, 0x76, 4, 4, make([]byte, 15))} {
		if _, err := (Decoder{}).Decode(data); err == nil {
			t.Fatalf("decoded malformed %x", data[:16])
		}
	}
}

func TestXboxResourceOffsetsAndRawPixelCollision(t *testing.T) {
	for _, offset := range []int{32, 0x7e0} {
		resource := make([]byte, offset)
		le.PutUint32(resource, 0x00840001)
		le.PutUint32(resource[12:], 0x0001002a)
		if offset == 32 {
			le.PutUint32(resource[20:], 1)
		}
		le.PutUint32(resource[28:], 4)
		data := pvrt(6, 0x70, 1, 1, append(resource, 1, 2, 3, 4))
		img, err := Decode(bytes.NewReader(data))
		if err != nil || img.At(0, 0) != (color.NRGBA{3, 2, 1, 4}) {
			t.Fatalf("offset %d: %v, %v", offset, img, err)
		}
		if _, err := Decode(bytes.NewReader(data[:len(data)-1])); err == nil {
			t.Fatalf("truncated resource at %d", offset)
		}
		if offset == 32 {
			// Some emitters leave the native descriptor out of the outer chunk length.
			le.PutUint32(data[4:], 12)
			img, err = Decode(bytes.NewReader(data))
			if err != nil || img.At(0, 0) != (color.NRGBA{3, 2, 1, 4}) {
				t.Fatalf("external descriptor: %v, %v", img, err)
			}
			le.PutUint32(data[16+28:], 3)
			if _, err := Decode(bytes.NewReader(data)); err == nil {
				t.Fatal("accepted resource with a short declared surface")
			}
		}
	}
	raw := make([]byte, 32)
	le.PutUint32(raw, 0x00840001)
	le.PutUint32(raw[12:], 0xffffffff)
	raw = append(raw, make([]byte, 12)...)
	img, err := Decode(bytes.NewReader(pvrt(6, 0x71, 2, 4, raw)))
	if err != nil || img.At(0, 0) != (color.NRGBA{132, 0, 1, 0}) {
		t.Fatalf("raw pixel prefix: %v, %v", img, err)
	}
}

func TestPremultipliedDXT2AndDXT4(t *testing.T) {
	for _, tc := range []struct {
		layout byte
		alpha  []byte
	}{
		{0x75, bytes.Repeat([]byte{0x55}, 8)}, {0x79, []byte{85, 0, 0, 0, 0, 0, 0, 0}},
	} {
		// Red endpoint 10/31 maps to 82 before division by 85/255.
		block := append(tc.alpha, 0, 0x50, 0, 0, 0, 0, 0, 0)
		img, err := Decode(bytes.NewReader(pvrt(0, tc.layout, 4, 4, block)))
		if err != nil || img.At(0, 0) != (color.NRGBA{246, 0, 0, 85}) {
			t.Fatalf("layout %x: %v, %v", tc.layout, img, err)
		}
	}
}
