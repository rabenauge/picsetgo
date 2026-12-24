package all_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func macPaintFile(wrapped bool) []byte {
	b := make([]byte, 512)
	b[3], b[4] = 2, 0xaa
	// No-op, two literal bytes, then 70 white bytes.
	b = append(b, 0x80, 1, 0x81, 0x40, 187, 0)
	b = append(b, bytes.Repeat([]byte{185, 0}, 718)...)
	b = append(b, 185, 255)
	if !wrapped {
		return b
	}
	header := make([]byte, 128)
	header[1] = 4
	copy(header[2:], "Test")
	copy(header[65:], "PNTGMPNT")
	binary.BigEndian.PutUint32(header[83:], uint32(len(b)))
	return append(append(header, b...), make([]byte, 128)...)
}

func TestMacPaintImport(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, wrapped := range []bool{false, true} {
		b := macPaintFile(wrapped)
		img, err := picsetgo.DecodeReader(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "macpaint" || img.Bounds() != image.Rect(0, 0, 576, 720) {
			t.Fatalf("%s %v", img.Format, img.Bounds())
		}
		for _, pt := range []struct {
			x, y int
			want byte
		}{{0, 0, 0}, {1, 0, 255}, {7, 0, 0}, {9, 0, 0}, {0, 1, 255}, {575, 719, 0}} {
			if got := img.At(pt.x, pt.y); got != (color.Gray{Y: pt.want}) {
				t.Errorf("%+v got %v", pt, got)
			}
		}
		if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxPixels: 414719}); err == nil {
			t.Fatal("ignored size limit")
		}
		if img.Meta["version"] != 2 || img.Meta["macBinary"] != wrapped || wrapped && img.Meta["filename"] != "Test" {
			t.Errorf("meta=%v", img.Meta)
		}
		key, err := all.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
		if err != nil || key != "macpaint" {
			t.Fatalf("metadata format=%q err=%v", key, err)
		}
		m, err := r.Read(t.Context(), key, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if m.Width != 576 || m.Height != 720 || m.Technical.BitsPerPixel != 1 || m.Technical.Compression != "PackBits" || m.Technical.FormatVersion != "2" || m.Retro.Platform != "Macintosh" {
			t.Fatalf("metadata %+v %+v", m, m.Technical)
		}
		if len(m.Native) == 0 || m.Native[len(m.Native)-1].Data[0] != 0xaa {
			t.Fatal("missing fill patterns")
		}
	}
}

func TestMacPaintStructure(t *testing.T) {
	raw := macPaintFile(false)
	raw[3] = 0
	if info, err := picsetgo.Identify(raw); err != nil || info.Format != "macpaint" || info.Width != 576 {
		t.Fatalf("%+v %v", info, err)
	}
	crossing := bytes.Clone(raw)
	crossing[516] = 186
	fork := macPaintFile(true)
	binary.BigEndian.PutUint32(fork[83:], 512)
	for _, bad := range [][]byte{raw[:len(raw)-1], make([]byte, 2048), crossing, fork} {
		if info, _ := picsetgo.Identify(bad); info.Format == "macpaint" {
			t.Fatalf("false match for %d bytes", len(bad))
		}
		if key, _ := all.Detect(t.Context(), bytes.NewReader(bad), int64(len(bad))); key == "macpaint" {
			t.Fatal("false metadata match")
		}
	}
}
