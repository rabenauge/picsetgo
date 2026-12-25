package tga

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncodeTruecolor(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-1, 4, 1, 5))
	copy(src.Pix, []byte{1, 2, 3, 255, 4, 5, 6, 255})
	var out bytes.Buffer
	if err := Encode(&out, src); err != nil {
		t.Fatal(err)
	}
	want := append(makeTGAHeader(2, 2, 1, 24, 0x20, 0, 0), 3, 2, 1, 6, 5, 4)
	want = append(want, make([]byte, 8)...)
	want = append(want, "TRUEVISION-XFILE.\x00"...)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("encoded %x", out.Bytes())
	}
}

func TestEncodeAlphaAndRLE(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 132, 2))
	for y := range 2 {
		src.SetNRGBA(129, y, color.NRGBA{1, 2, 3, 4})
		src.SetNRGBA(130, y, color.NRGBA{5, 6, 7, 0})
	}
	for _, rle := range []bool{false, true} {
		var out bytes.Buffer
		if err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: src}, &EncodeOptions{RLE: rle}); err != nil {
			t.Fatal(err)
		}
		b := out.Bytes()
		if b[16] != 32 || b[17] != 0x28 {
			t.Fatalf("header %x", b[:18])
		}
		if rle {
			row := []byte{255, 0, 0, 0, 0, 3, 0, 0, 0, 0, 3, 2, 1, 4, 7, 6, 5, 0, 0, 0, 0, 0}
			if b[2] != 10 || !bytes.Equal(b[18:len(b)-26], bytes.Repeat(row, 2)) {
				t.Fatalf("RLE %x", b)
			}
		}
		got, err := (Decoder{}).Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Image.(*image.NRGBA).Pix, src.Pix) {
			t.Error("pixels changed")
		}
	}
}

func TestEncodeErrors(t *testing.T) {
	src := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	if err := (Encoder{}).Encode(io.Discard, src, 42); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatal(err)
	}
	if err := Encode(io.Discard, &image.Gray{Rect: image.Rect(0, 0, 65536, 1)}); err == nil {
		t.Fatal("oversize accepted")
	}
}
