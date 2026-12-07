package neochrome

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeNEOLowResolution(t *testing.T) {
	screen := make([]byte, screenDataSize)
	binary.BigEndian.PutUint16(screen[0:2], 0x8000) // pixel 0: plane 0 => color 1
	binary.BigEndian.PutUint16(screen[2:4], 0x4000) // pixel 1: plane 1 => color 2

	data := makeNEOImage(0, []uint16{
		0x0000,
		0x0700, // red
		0x0070, // green
	}, screen)
	copy(data[36:48], []byte("TEST    NEO"))
	binary.BigEndian.PutUint16(data[48:50], 0x8012)
	binary.BigEndian.PutUint16(data[50:52], 0x8003)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "neochrome" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Meta["resolution"] != "low" {
		t.Fatalf("resolution = %v", img.Meta["resolution"])
	}
	if img.Meta["filename"] != "TEST    NEO" {
		t.Fatalf("filename = %q", img.Meta["filename"])
	}
	if img.Meta["animationValid"] != true || img.Meta["animationActive"] != true {
		t.Fatalf("animation meta = %v", img.Meta)
	}
	checks := []struct {
		x    int
		want color.RGBA
	}{
		{0, color.RGBA{255, 0, 0, 255}},
		{1, color.RGBA{0, 255, 0, 255}},
	}
	for _, c := range checks {
		got := color.RGBAModel.Convert(img.Image.At(c.x, 0)).(color.RGBA)
		if got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodeNEOMediumResolution(t *testing.T) {
	screen := make([]byte, screenDataSize)
	binary.BigEndian.PutUint16(screen[0:2], 0x8000) // pixel 0: color 1
	binary.BigEndian.PutUint16(screen[2:4], 0x4000) // pixel 1: color 2

	data := makeNEOImage(1, []uint16{
		0x0000,
		0x0700,
		0x0070,
	}, screen)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	got := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	if got != (color.RGBA{0, 255, 0, 255}) {
		t.Fatalf("pixel 1 = %#v", got)
	}
}

func TestDecodeNEOHighResolution(t *testing.T) {
	screen := make([]byte, screenDataSize)
	screen[0] = 0x80

	data := makeNEOImage(2, nil, screen)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 400 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	if got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
}

func makeNEOImage(resID int, palette []uint16, screen []byte) []byte {
	data := make([]byte, neoSize)
	binary.BigEndian.PutUint16(data[2:4], uint16(resID))
	for i, c := range palette {
		if i >= 16 {
			break
		}
		binary.BigEndian.PutUint16(data[4+i*2:6+i*2], c)
	}
	binary.BigEndian.PutUint16(data[58:60], 320)
	binary.BigEndian.PutUint16(data[60:62], 200)
	copy(data[headerSize:], screen)
	return data
}
