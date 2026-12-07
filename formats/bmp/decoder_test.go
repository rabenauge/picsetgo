package bmp

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeBMP24(t *testing.T) {
	header := make([]byte, 54)
	copy(header[0:2], []byte("BM"))
	binary.LittleEndian.PutUint32(header[2:6], 70)
	binary.LittleEndian.PutUint32(header[10:14], 54)
	binary.LittleEndian.PutUint32(header[14:18], 40)
	binary.LittleEndian.PutUint32(header[18:22], 2)
	binary.LittleEndian.PutUint32(header[22:26], 2)
	binary.LittleEndian.PutUint16(header[26:28], 1)
	binary.LittleEndian.PutUint16(header[28:30], 24)

	row0 := []byte{0xFF, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00} // blue, white + padding
	row1 := []byte{0x00, 0x00, 0xFF, 0x00, 0xFF, 0x00, 0x00, 0x00} // red, green + padding
	data := append(header, row0...)
	data = append(data, row1...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "bmp" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}

	expected := []color.RGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 255, B: 0, A: 255},
		{R: 0, G: 0, B: 255, A: 255},
		{R: 255, G: 255, B: 255, A: 255},
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			got := color.RGBAModel.Convert(img.Image.At(x, y)).(color.RGBA)
			want := expected[y*2+x]
			if got != want {
				t.Fatalf("pixel(%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestDecodeBMP8Palette(t *testing.T) {
	header := make([]byte, 54)
	copy(header[0:2], []byte("BM"))
	binary.LittleEndian.PutUint32(header[2:6], 66)
	binary.LittleEndian.PutUint32(header[10:14], 62)
	binary.LittleEndian.PutUint32(header[14:18], 40)
	binary.LittleEndian.PutUint32(header[18:22], 2)
	binary.LittleEndian.PutUint32(header[22:26], 1)
	binary.LittleEndian.PutUint16(header[26:28], 1)
	binary.LittleEndian.PutUint16(header[28:30], 8)
	binary.LittleEndian.PutUint32(header[46:50], 2)

	palette := []byte{
		0x00, 0x00, 0xFF, 0x00,
		0x00, 0xFF, 0x00, 0x00,
	}
	pixels := []byte{0x00, 0x01, 0x00, 0x00}
	data := append(header, palette...)
	data = append(data, pixels...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "bmp" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}

	expected := []color.RGBA{{R: 255, G: 0, B: 0, A: 255}, {R: 0, G: 255, B: 0, A: 255}}
	for x := 0; x < 2; x++ {
		got := color.RGBAModel.Convert(img.Image.At(x, 0)).(color.RGBA)
		if got != expected[x] {
			t.Fatalf("pixel(%d) = %v, want %v", x, got, expected[x])
		}
	}
}

func TestDecodeBMPRejectsOversizedDimensions(t *testing.T) {
	header := make([]byte, 54)
	copy(header[0:2], []byte("BM"))
	binary.LittleEndian.PutUint32(header[10:14], 54)
	binary.LittleEndian.PutUint32(header[14:18], 40)
	binary.LittleEndian.PutUint32(header[18:22], 100_001)
	binary.LittleEndian.PutUint32(header[22:26], 1_001)
	binary.LittleEndian.PutUint16(header[26:28], 1)
	binary.LittleEndian.PutUint16(header[28:30], 24)

	if _, err := (Decoder{}).Decode(header); err == nil {
		t.Fatal("Decode accepted oversized dimensions")
	}
}
