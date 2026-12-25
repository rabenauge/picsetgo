package dds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncodeRGBA8(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-2, 3, 1, 5))
	copy(src.Pix, []byte{1, 2, 3, 0, 45, 56, 67, 128, 255, 42, 12, 255, 77, 88, 255, 254})
	var b bytes.Buffer
	if err := Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	if len(data) != 148+len(src.Pix) || string(data[:4]) != "DDS " || string(data[84:88]) != "DX10" || !bytes.Equal(data[148:], src.Pix) {
		t.Fatalf("bad DDS %x", data)
	}
	for off, want := range map[int]uint32{4: 124, 8: 0x100f, 12: 2, 16: 3, 20: 12, 28: 1, 76: 32, 80: 4, 108: 0x1000, 128: 29, 132: 3, 140: 1, 144: 1} {
		if got := binary.LittleEndian.Uint32(data[off:]); got != want {
			t.Errorf("offset %d: %x want %x", off, got, want)
		}
	}
	img, err := DecodeMipLevel(bytes.NewReader(data), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Image.(*image.NRGBA).Pix, src.Pix) {
		t.Fatal("RGBA changed")
	}
}

func TestEncodeDDSLevels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, -1, 12, 6))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	src.SetNRGBA(11, 5, color.NRGBA{255, 0, 0, 255})
	for _, tt := range []struct {
		codec string
		dxgi  uint32
		size  int
		alpha uint32
	}{
		{"rgba8", 28, 4, 1}, {"BC1", 71, 8, 1}, {"bc2", 74, 16, 1}, {"bc3", 77, 16, 1}, {"bc4", 80, 8, 3}, {"bc5", 83, 16, 3}, {"bc6h", 95, 16, 3}, {"bc6h-sf16", 96, 16, 3}, {"bc7", 98, 16, 1},
	} {
		t.Run(tt.codec, func(t *testing.T) {
			opts := &EncodeOptions{Compression: tt.codec, SRGB: new(false), Mipmaps: 3}
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "dds", &picsetgo.EncodeOptions{FormatOptions: opts})
			if err != nil {
				t.Fatal(err)
			}
			get := binary.LittleEndian.Uint32
			flags, pitch, count := uint32(0xa1007), 6*tt.size, 9
			if tt.size == 4 {
				flags, pitch, count = 0x2100f, 36, 63+12+2+1
			}
			if len(data) != 148+count*tt.size || get(data[8:]) != flags || int(get(data[20:])) != pitch || get(data[28:]) != 4 || get(data[108:]) != 0x401008 || get(data[128:]) != tt.dxgi || get(data[144:]) != tt.alpha {
				t.Fatalf("size %d header %x", len(data), data[:148])
			}
			for level := range 4 {
				img, err := DecodeMipLevel(bytes.NewReader(data), level)
				if err != nil {
					t.Fatal(level, err)
				}
				if img.Bounds().Size() != image.Pt(max(1, 9>>level), max(1, 7>>level)) {
					t.Fatal(img.Bounds())
				}
				if tt.dxgi == 95 || tt.dxgi == 96 {
					r, _, _, _ := img.Image.(*FloatImage).RGBAFloat32At(0, 0)
					if r < 0.95 || r > 1.05 {
						t.Fatal(r)
					}
				} else if level == 0 && tt.dxgi != 80 {
					r, g, b, a := img.At(8, 6).RGBA()
					if r < 64000 || g > 1000 || b > 1000 || a != 65535 {
						t.Fatal("edge", r, g, b, a)
					}
				}
			}
		})
	}
}

func TestEncodeDDSValidation(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 2))}
	for _, opt := range []any{123, &EncodeOptions{Compression: "bc8"}, &EncodeOptions{Mipmaps: -1}, &EncodeOptions{Mipmaps: 2}, &EncodeOptions{Compression: "bc5", SRGB: new(true)}} {
		var b bytes.Buffer
		if err := (Encoder{}).Encode(&b, img, opt); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || b.Len() != 0 {
			t.Fatal(opt, err, b.Len())
		}
	}
	if err := Encode(io.Discard, &image.Gray{Rect: image.Rect(0, 0, 16385, 1)}); err == nil {
		t.Fatal("oversize accepted")
	}
}
