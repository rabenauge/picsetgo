package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func impulseFile(kind string, w, h uint16, body []byte) []byte {
	hdr := make([]byte, 20)
	binary.BigEndian.PutUint16(hdr, w)
	binary.BigEndian.PutUint16(hdr[2:], h)
	hdr[8], hdr[10], hdr[14], hdr[15] = 25, 4, 2, 1
	if kind == "RGBN" {
		hdr[8] = 13
	}
	return animTestForm(kind, testChunk{"BMHD", hdr}, testChunk{"CAMG", []byte{0, 0, 0x80, 0}}, testChunk{"NAME", []byte("Sky")}, testChunk{"BODY", body}, testChunk{"ANNO", []byte("note")})
}

func deepFile(w, h, compression byte, elements, body []byte, extra ...testChunk) []byte {
	dpel := binary.BigEndian.AppendUint32(nil, uint32(len(elements)/2))
	for _, v := range elements {
		dpel = append(dpel, 0, v)
	}
	chunks := []testChunk{{"DGBL", []byte{0, 80, 0, 40, 0, compression, 2, 1}}, {"DPEL", dpel}, {"DLOC", []byte{0, w, 0, h, 255, 255, 0, 2}}, {"NAME", []byte("Sky")}}
	chunks = append(chunks, extra...)
	return animTestForm("DEEP", append(chunks, testChunk{"DBOD", body}, testChunk{"ANNO", []byte("note")})...)
}

func TestDirectIFFImport(t *testing.T) {
	rgb := []byte{1, 8, 2, 8, 3, 8}
	table := make([]byte, 32)
	table[3], table[4], table[5] = 20, 255, 255
	for _, tc := range []struct {
		name, format string
		data         []byte
		w, h         int
		first, last  color.NRGBA
	}{
		{"genlock across rows", "rgb8", impulseFile("RGB8", 2, 2, []byte{1, 2, 3, 3, 4, 5, 6, 0x81}), 2, 2, color.NRGBA{1, 2, 3, 255}, color.NRGBA{4, 5, 6, 0}},
		{"extended counts", "rgbn", impulseFile("RGBN", 132, 2, []byte{0x12, 0x38, 8, 0xfa, 0x00, 0, 1, 0}), 132, 2, color.NRGBA{17, 34, 51, 0}, color.NRGBA{255, 170, 0, 255}},
		{"BGR", "deep", deepFile(2, 1, 0, []byte{3, 8, 2, 8, 1, 8}, []byte{1, 2, 3, 4, 5, 6}), 2, 1, color.NRGBA{3, 2, 1, 255}, color.NRGBA{6, 5, 4, 255}},
		{"pixel RLE", "deep", deepFile(2, 2, 1, []byte{4, 8, 1, 8, 2, 8, 3, 8}, []byte{254, 128, 1, 2, 3, 0, 255, 4, 5, 6}), 2, 2, color.NRGBA{1, 2, 3, 128}, color.NRGBA{4, 5, 6, 255}},
		{"packed", "deep", deepFile(2, 1, 0, []byte{1, 5, 2, 6, 3, 5}, []byte{248, 0, 7, 224}), 2, 1, color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}},
		{"TVDC", "deep", deepFile(3, 2, 5, rgb, []byte{0x10, 0x10, 0x02, 0x22, 0x20, 0x02, 0x11, 0x10, 0x10, 0x10}, testChunk{"TVDC", table}), 3, 2, color.NRGBA{20, 0, 255, 255}, color.NRGBA{0, 60, 20, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := picsetgo.Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != tc.format || img.Bounds() != image.Rect(0, 0, tc.w, tc.h) || img.At(0, 0) != tc.first || img.At(tc.w-1, tc.h-1) != tc.last {
				t.Fatalf("%s %v first %v last %v", img.Format, img.Bounds(), img.At(0, 0), img.At(tc.w-1, tc.h-1))
			}
			cfg, err := DecodeConfig(bytes.NewReader(tc.data))
			if err != nil || cfg.Width != tc.w || cfg.Height != tc.h || cfg.ColorModel != img.ColorModel() {
				t.Fatalf("config %+v %v", cfg, err)
			}
			if _, err := Decode(bytes.NewReader(tc.data)); err != nil {
				t.Fatal(err)
			}
			m, err := decoded.FromImage(img)
			if err != nil || m.Fields[metadata.Title][0] != "Sky" || m.Fields[metadata.Comments][0] != "note" || m.Fields[metadata.PixelAspectRatio][0] != "2:1" {
				t.Fatalf("metadata %+v, %v", m, err)
			}
			if _, err := picsetgo.DecodeWithLimits(tc.data, picsetgo.DecodeLimits{MaxPixels: 1}); err == nil {
				t.Fatal("pixel limit ignored")
			}
		})
	}
}

func TestDeep16Bit(t *testing.T) {
	b := animTestForm("DEEP", testChunk{"DGBL", []byte{0, 1, 0, 1, 0, 0, 1, 1}}, testChunk{"DPEL", []byte{0, 0, 0, 3, 0, 1, 0, 16, 0, 2, 0, 16, 0, 3, 0, 16}}, testChunk{"DBOD", []byte{1, 2, 3, 4, 5, 6}})
	img, err := picsetgo.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA64{0x102, 0x304, 0x506, 0xffff}) {
		t.Fatal(got)
	}
}

func TestDirectIFFRejectsCorruptData(t *testing.T) {
	rgb := []byte{1, 8, 2, 8, 3, 8}
	for i, b := range [][]byte{
		impulseFile("RGBN", 1, 1, []byte{0, 0, 0, 0}),
		impulseFile("RGB8", 1, 1, []byte{0, 0, 0, 2}),
		impulseFile("RGB8", 65535, 65535, []byte{0, 0, 0, 1}),
		deepFile(2, 1, 0, rgb, []byte{1, 2, 3}),
		deepFile(2, 1, 1, rgb, []byte{254, 1, 2, 3}),
		deepFile(2, 1, 1, rgb, []byte{1, 1, 2, 3}),
		deepFile(2, 1, 5, rgb, []byte{0, 0, 0}),
		deepFile(2, 1, 5, rgb, []byte{2, 1, 1}, testChunk{"TVDC", make([]byte, 32)}),
		deepFile(1, 1, 0, []byte{1, 8, 1, 8, 3, 8}, []byte{1, 2, 3}),
		deepFile(1, 1, 2, rgb, []byte{1, 2, 3}),
	} {
		if _, err := picsetgo.Decode(b); err == nil {
			t.Errorf("%d: decoded invalid image", i)
		}
	}
}

func TestRGB8ADProFormSize(t *testing.T) {
	// Art Department Professional counts the four-byte FORM type twice.
	b := animTestForm("RGB8", testChunk{"BMHD", []byte{0, 2, 0, 1, 0, 0, 0, 0, 25, 0, 4, 0, 0, 0, 1, 1, 0, 2, 0, 1}}, testChunk{"ANNO", []byte("ADPro\x00")}, testChunk{"BODY", []byte{5, 6, 7, 2}})
	binary.BigEndian.PutUint32(b[4:], uint32(len(b)-4))
	img, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxPixels: 2})
	if err != nil {
		t.Fatal(err)
	}
	if img.At(1, 0) != (color.NRGBA{5, 6, 7, 255}) || len(img.Warnings) == 0 {
		t.Fatal(img)
	}
	m, err := decoded.FromImage(img)
	if err != nil || !slices.Equal(m.Fields[metadata.Comments], []string{"ADPro"}) || !bytes.Equal(m.Native[0].Data, []byte("ADPro\x00")) {
		t.Fatalf("comments %+v, %v", m, err)
	}
	if _, err := picsetgo.Decode(b[:len(b)-1]); err == nil {
		t.Fatal("truncated BODY accepted")
	}
}

func TestDeepTVPaintAlpha(t *testing.T) {
	b := deepFile(2, 1, 1, []byte{17, 8, 1, 8, 2, 8, 3, 8}, []byte{255, 128, 64, 32, 1})
	img, err := picsetgo.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.RGBA{64, 32, 1, 128}) {
		t.Fatalf("premultiplied pixel %v", got)
	}
	cfg, err := DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.ColorModel != color.RGBAModel {
		t.Fatalf("%v %v", cfg, err)
	}
}

func TestDeepFirstBitmap(t *testing.T) {
	b := deepFile(1, 1, 0, []byte{1, 8, 2, 8, 3, 8}, []byte{9, 8, 7},
		testChunk{"DBOD", []byte{1, 2, 3}},
		testChunk{"DLOC", []byte{0, 80, 0, 40, 0, 0, 0, 0}})
	img, err := picsetgo.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 1, 1) || img.At(0, 0) != (color.NRGBA{1, 2, 3, 255}) || len(img.Warnings) == 0 {
		t.Fatalf("first image %+v", img)
	}
}
