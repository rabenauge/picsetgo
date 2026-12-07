package qoi

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeQOIRGBA(t *testing.T) {
	header := make([]byte, 14)
	copy(header[0:4], []byte("qoif"))
	binary.BigEndian.PutUint32(header[4:8], 2)
	binary.BigEndian.PutUint32(header[8:12], 1)
	header[12] = 4
	header[13] = 0

	data := append(header, 0xff, 255, 0, 0, 255)
	data = append(data, 0xff, 0, 255, 0, 255)
	data = append(data, []byte{0, 0, 0, 0, 0, 0, 0, 1}...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "qoi" {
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

func TestDecodeQOIRGBChunkKeepsPreviousAlpha(t *testing.T) {
	header := make([]byte, 14)
	copy(header[0:4], []byte("qoif"))
	binary.BigEndian.PutUint32(header[4:8], 2)
	binary.BigEndian.PutUint32(header[8:12], 1)
	header[12] = 4
	header[13] = 0

	data := append(header, 0xff, 255, 0, 0, 128)
	data = append(data, 0xfe, 0, 255, 0)
	data = append(data, []byte{0, 0, 0, 0, 0, 0, 0, 1}...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}

	expected := []color.NRGBA{{R: 255, G: 0, B: 0, A: 128}, {R: 0, G: 255, B: 0, A: 128}}
	for x := 0; x < 2; x++ {
		got := color.NRGBAModel.Convert(img.Image.At(x, 0)).(color.NRGBA)
		if got != expected[x] {
			t.Fatalf("pixel(%d) = %v, want %v", x, got, expected[x])
		}
	}
}

func TestDecodeQOIRejectsOversizedDimensions(t *testing.T) {
	header := make([]byte, 14)
	copy(header[0:4], []byte("qoif"))
	binary.BigEndian.PutUint32(header[4:8], 100_001)
	binary.BigEndian.PutUint32(header[8:12], 1_001)
	header[12] = 4
	header[13] = 0

	data := append(header, []byte{0, 0, 0, 0, 0, 0, 0, 1}...)
	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode accepted oversized dimensions")
	}
}
