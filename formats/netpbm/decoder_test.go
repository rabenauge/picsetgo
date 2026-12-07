package netpbm

import (
	"image/color"
	"testing"
)

func TestDecodeP1(t *testing.T) {
	data := []byte("P1\n# test\n2 2\n1 0\n0 1\n")
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "pbm" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeP1SkipsCommentsAfterWhitespace(t *testing.T) {
	data := []byte("P1\n \t# test\n2 2\n1 0\n0 1\n")
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeP4RejectsTruncatedData(t *testing.T) {
	data := []byte("P4\n9 2\n")
	data = append(data, 0x80, 0x00, 0x40)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for truncated P4 data")
	}
}

func TestDecodeP5(t *testing.T) {
	// P5 2x2 maxval 255, pixels: 0,128,192,255
	data := []byte("P5\n2 2\n255\n")
	data = append(data, []byte{0, 128, 192, 255}...)
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "pgm" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeP5RejectsTruncatedData(t *testing.T) {
	data := []byte("P5\n2 2\n255\n")
	data = append(data, []byte{0, 128}...)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for truncated P5 data")
	}
}

func TestDecodeP5RejectsOversizedDimensions(t *testing.T) {
	data := []byte("P5\n100001 1001\n255\n")

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode accepted oversized dimensions")
	}
}

func TestDecodeP6(t *testing.T) {
	// P6 1x2 maxval 255, pixels: red, green
	data := []byte("P6\n1 2\n255\n")
	data = append(data, []byte{255, 0, 0, 0, 255, 0}...)
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "ppm" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 1 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeP6RejectsTruncatedData(t *testing.T) {
	data := []byte("P6\n1 2\n255\n")
	data = append(data, []byte{255, 0, 0, 0}...)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for truncated P6 data")
	}
}

func TestDecodeP7PAMRGB(t *testing.T) {
	data := []byte("P7\nWIDTH 2\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\n")
	data = append(data, []byte{255, 0, 0, 0, 255, 0}...)
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "pam" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}

	expected := []color.RGBA{
		{R: 255, G: 0, B: 0, A: 255},
		{R: 0, G: 255, B: 0, A: 255},
	}
	for x := 0; x < 2; x++ {
		got := color.RGBAModel.Convert(img.Image.At(x, 0)).(color.RGBA)
		if got != expected[x] {
			t.Fatalf("pixel(%d) = %v, want %v", x, got, expected[x])
		}
	}
}
