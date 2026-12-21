package pvr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func dcFixture(pixel, layout byte, w, h int, body []byte) []byte {
	header := make([]byte, 16)
	copy(header, "PVRT")
	binary.LittleEndian.PutUint32(header[4:], uint32(8+len(body)))
	header[8], header[9] = pixel, layout
	binary.LittleEndian.PutUint16(header[12:], uint16(w))
	binary.LittleEndian.PutUint16(header[14:], uint16(h))
	return append(header, body...)
}

func TestDreamcastTwiddleAndMipOffsets(t *testing.T) {
	colors := []byte{0x00, 0xf8, 0x1f, 0x00, 0xe0, 0x07, 0xff, 0xff}
	for _, tc := range []struct {
		layout byte
		skip   int
	}{{1, 0}, {2, 4}, {0x12, 8}} {
		b := dcFixture(1, tc.layout, 2, 2, append(append(make([]byte, tc.skip), colors...), 0xaa, 0xaa))
		im, err := decodeDreamcast(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
		for i, c := range want {
			if got := im.At(i%2, i/2); got != c {
				t.Errorf("layout %x pixel %d = %v, want %v", tc.layout, i, got, c)
			}
		}
	}
}

func TestDreamcastRectangleAndStride(t *testing.T) {
	for _, tc := range []struct {
		pixel, layout byte
		w, h          int
		body          []byte
		x, y          int
		want          color.NRGBA
	}{
		{0, 9, 3, 1, []byte{0, 0, 0, 0, 0, 0x7c}, 2, 0, color.NRGBA{255, 0, 0, 0}},
		{2, 11, 3, 1, []byte{0, 0, 0, 0, 0x23, 0x41}, 2, 0, color.NRGBA{17, 34, 51, 68}},
		{1, 13, 4, 2, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xf8, 0, 0, 0, 0}, 2, 1, color.NRGBA{255, 0, 0, 255}},
		{1, 13, 2, 4, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xf8, 0, 0}, 1, 2, color.NRGBA{255, 0, 0, 255}},
		{3, 9, 2, 1, []byte{128, 100, 160, 20}, 0, 0, color.NRGBA{144, 78, 100, 255}},
		{3, 1, 2, 2, []byte{128, 100, 128, 60, 160, 20, 128, 30}, 1, 0, color.NRGBA{64, 0, 20, 255}},
	} {
		b := dcFixture(tc.pixel, tc.layout, tc.w, tc.h, tc.body)
		im, err := decodeDreamcast(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := im.At(tc.x, tc.y); got != tc.want {
			t.Errorf("layout %x pixel %d,%d = %v, want %v", tc.layout, tc.x, tc.y, got, tc.want)
		}
	}
}

func TestDreamcastVQCodebook(t *testing.T) {
	for _, tc := range []struct {
		layout           byte
		size, book, skip int
	}{{3, 4, 2048, 0}, {4, 4, 2048, 2}, {16, 4, 128, 0}, {17, 4, 128, 2}, {16, 32, 256, 0}, {17, 32, 512, 86}, {16, 64, 1024, 0}, {17, 64, 2048, 342}} {
		body := make([]byte, tc.book+tc.skip+tc.size*tc.size/4)
		copy(body[8:], []byte{0, 0xf8, 0x1f, 0, 0xe0, 7, 0xff, 0xff})
		body[tc.book+tc.skip+2] = 1 // block (1,0)
		b := dcFixture(1, tc.layout, tc.size, tc.size, body)
		im, err := decodeDreamcast(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}} {
			if got := im.At(2+i%2, i/2); got != c {
				t.Errorf("layout %x, size %d, pixel %d = %v, want %v", tc.layout, tc.size, i, got, c)
			}
		}
	}
}

func TestDreamcastPaletteIndexOrder(t *testing.T) {
	// Two BGRA8888 entries in a standalone PVPL chunk.
	pal := []byte{'P', 'V', 'P', 'L', 16, 0, 0, 0, 6, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 255, 0x33, 0x22, 0x11, 0x44}
	for _, tc := range []struct {
		layout byte
		body   []byte
	}{
		{5, []byte{0x10, 0}}, {6, []byte{0xff, 0xff, 0x10, 0}},
		{7, []byte{0, 1, 0, 0}}, {8, []byte{0xff, 0xff, 0xff, 0xff, 0, 1, 0, 0}},
	} {
		b := dcFixture(6, tc.layout, 2, 2, tc.body)
		im, err := decodeDreamcast(b, pal)
		if err != nil {
			t.Fatal(err)
		}
		if got := im.At(0, 1); got != (color.NRGBA{0x11, 0x22, 0x33, 0x44}) {
			t.Errorf("layout %x pixel 0,1 = %v", tc.layout, got)
		}
		if got := im.At(1, 0); got != (color.NRGBA{0, 0, 0, 255}) {
			t.Errorf("layout %x pixel 1,0 = %v", tc.layout, got)
		}
		var missing *picsetgo.CompanionRequiredError
		if _, err := picsetgo.Decode(b); !errors.As(err, &missing) || missing.Kind != "palette" || missing.Extension != ".pvp" {
			t.Errorf("layout %x missing palette: %v", tc.layout, err)
		}
		if _, err := picsetgo.Decode(b[:len(b)-1]); err == nil || errors.As(err, &missing) {
			t.Errorf("layout %x requested a palette for truncated data: %v", tc.layout, err)
		}
		for _, invalid := range [][]byte{{}, pal[:len(pal)-1]} {
			if _, err := picsetgo.DecodeWithPalette(b, invalid); err == nil || errors.As(err, &missing) {
				t.Errorf("layout %x invalid PVPL should fail without another request: %v", tc.layout, err)
			}
		}
	}
	b := dcFixture(6, 5, 2, 2, []byte{0x2, 0})
	if _, err := decodeDreamcast(b, pal); err == nil {
		t.Fatal("accepted out-of-bounds index")
	}
}

func TestDreamcastSignaturesAndHeaderOnlyConfig(t *testing.T) {
	for _, size := range []int{0, 4, 8} {
		var prefix []byte
		if size > 0 {
			prefix = make([]byte, 8+size)
			copy(prefix, "GBIX")
			prefix[4] = byte(size)
			copy(prefix[8:], []byte{0x12, 0x34, 0x56, 0x78})
		}
		b := append(prefix, dcFixture(1, 9, 2, 1, []byte{0, 0xf8, 0, 0})...)
		if !dreamcastMatch(b[:len(prefix)+10]) {
			t.Fatal("missed Dreamcast layout signature")
		}
		cfg, err := dreamcastConfig(bytes.NewReader(b[:len(prefix)+16]))
		if err != nil || cfg.Width != 2 || cfg.Height != 1 {
			t.Fatalf("config = %v, %v", cfg, err)
		}
		im, err := decodeDreamcast(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if size > 0 && im.Meta["globalIndex"] != uint32(0x78563412) {
			t.Errorf("index %v", im.Meta)
		}
		for _, layout := range []byte{0, 0x60, 0x6d, 0x70, 0x7c, 0xff} {
			b[len(prefix)+9] = layout
			if dreamcastMatch(b) {
				t.Errorf("claimed layout %x", layout)
			}
		}
	}
}

func TestDreamcastRejectsInvalidImages(t *testing.T) {
	for _, b := range [][]byte{
		dcFixture(1, 9, 65535, 65535, nil), dcFixture(1, 13, 3, 2, make([]byte, 12)), dcFixture(1, 2, 2, 4, make([]byte, 32)),
		dcFixture(1, 9, 2, 2, make([]byte, 7)), dcFixture(3, 9, 3, 2, make([]byte, 12)), dcFixture(4, 9, 2, 2, make([]byte, 8)),
		dcFixture(1, 0x10, 2, 2, append(make([]byte, 128), 16)),
	} {
		if _, err := decodeDreamcast(b, nil); err == nil {
			t.Errorf("accepted malformed header %x", b[:16])
		}
	}
}
