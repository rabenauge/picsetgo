package degas

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodePI1LowResolution(t *testing.T) {
	screen := make([]byte, screenDataSize)
	// Low-res screen memory stores four 16-bit plane words per 16-pixel group.
	binary.BigEndian.PutUint16(screen[0:2], 0x8000) // pixel 0: plane 0 => color 1
	binary.BigEndian.PutUint16(screen[2:4], 0x4000) // pixel 1: plane 1 => color 2

	data := makeDegasImage(0, false, []uint16{
		0x0000,
		0x0700, // red
		0x0070, // green
	}, screen)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "degas" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Meta["resolution"] != "low" {
		t.Fatalf("resolution = %v", img.Meta["resolution"])
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v", img.Bounds())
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

func TestDecodeCompressedPC1LowResolution(t *testing.T) {
	planar := make([]byte, screenDataSize)
	// Compressed DEGAS stores each scanline as plane 0 row, plane 1 row, etc.
	planar[0] = 0x80  // pixel 0: plane 0 => color 1
	planar[40] = 0x40 // pixel 1: plane 1 => color 2

	data := makeDegasImage(0, true, []uint16{
		0x0000,
		0x0700,
		0x0070,
	}, packBits(planar))

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["compressed"] != true {
		t.Fatalf("compressed = %v", img.Meta["compressed"])
	}
	got0 := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	if got0 != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("pixel 0 = %#v", got0)
	}
	got1 := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	if got1 != (color.RGBA{0, 255, 0, 255}) {
		t.Fatalf("pixel 1 = %#v", got1)
	}
}

func TestDecodePI3HighResolutionPaletteFlag(t *testing.T) {
	screen := make([]byte, screenDataSize)
	screen[0] = 0x80 // pixel 0 set

	data := makeDegasImage(2, false, []uint16{0x0001}, screen)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["resolution"] != "high" {
		t.Fatalf("resolution = %v", img.Meta["resolution"])
	}
	if img.Bounds().Dx() != 640 || img.Bounds().Dy() != 400 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	if got != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("pixel 0 = %#v", got)
	}
}

func makeDegasImage(resID int, compressed bool, palette []uint16, body []byte) []byte {
	header := make([]byte, headerSize)
	resWord := uint16(resID)
	if compressed {
		resWord |= compressedFlag
	}
	binary.BigEndian.PutUint16(header[0:2], resWord)
	for i, c := range palette {
		if i >= 16 {
			break
		}
		binary.BigEndian.PutUint16(header[2+i*2:4+i*2], c)
	}
	return append(header, body...)
}

func packBits(src []byte) []byte {
	out := make([]byte, 0, len(src)/2)
	for i := 0; i < len(src); {
		run := 1
		for i+run < len(src) && run < 128 && src[i+run] == src[i] {
			run++
		}
		if run >= 3 {
			out = append(out, byte(257-run), src[i])
			i += run
			continue
		}

		start := i
		i += run
		for i < len(src) {
			run = 1
			for i+run < len(src) && run < 128 && src[i+run] == src[i] {
				run++
			}
			if run >= 3 || i-start >= 128 {
				break
			}
			i += run
		}
		out = append(out, byte(i-start-1))
		out = append(out, src[start:i]...)
	}
	return out
}
