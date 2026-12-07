package tga

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestTGARLEVariantsAndOrientations(t *testing.T) {
	for _, tc := range []struct {
		name        string
		kind, depth byte
		palette     []byte
		samples     [3][]byte
		colors      [3]color.NRGBA
	}{
		{"indexed alpha", 9, 8, []byte{67, 45, 123, 128, 56, 34, 12, 0, 90, 80, 70, 255}, [3][]byte{{0}, {1}, {2}}, [3]color.NRGBA{{123, 45, 67, 128}, {12, 34, 56, 0}, {70, 80, 90, 255}}},
		{"truecolor alpha", 10, 32, nil, [3][]byte{{67, 45, 123, 128}, {56, 34, 12, 0}, {90, 80, 70, 255}}, [3]color.NRGBA{{123, 45, 67, 128}, {12, 34, 56, 0}, {70, 80, 90, 255}}},
		{"grayscale alpha", 11, 16, nil, [3][]byte{{60, 128}, {100, 0}, {220, 255}}, [3]color.NRGBA{{60, 60, 60, 128}, {100, 100, 100, 0}, {220, 220, 220, 255}}},
	} {
		for _, orientation := range []struct {
			bits byte
			want [4]int
		}{
			{0, [4]int{1, 2, 0, 0}}, {0x10, [4]int{2, 1, 0, 0}},
			{0x20, [4]int{0, 0, 1, 2}}, {0x30, [4]int{0, 0, 2, 1}},
		} {
			t.Run(fmt.Sprintf("%s/origin=%02x", tc.name, orientation.bits), func(t *testing.T) {
				paletteLength := len(tc.palette) / 4
				data := makeTGAHeader(tc.kind, 2, 2, tc.depth, orientation.bits|8, paletteLength, 32)
				data = append(data, tc.palette...)
				data = append(data, 0x81) // Two copies of the first sample.
				data = append(data, tc.samples[0]...)
				data = append(data, 0x01) // Two literal samples.
				data = append(data, tc.samples[1]...)
				data = append(data, tc.samples[2]...)
				original := bytes.Clone(data)
				img, err := (Decoder{}).Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, 2, 2) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				if img.Meta["compressed"] != true {
					t.Fatalf("metadata=%v", img.Meta)
				}
				encoded, err := picsetgo.EncodePNG(img)
				if err != nil {
					t.Fatal(err)
				}
				exported, err := png.Decode(bytes.NewReader(encoded))
				if err != nil {
					t.Fatal(err)
				}
				for i, index := range orientation.want {
					for name, decoded := range map[string]image.Image{"decoded": img.Image, "PNG": exported} {
						if got := color.NRGBAModel.Convert(decoded.At(i%2, i/2)); got != tc.colors[index] {
							t.Errorf("%s pixel(%d,%d)=%v, want %v", name, i%2, i/2, got, tc.colors[index])
						}
					}
				}
				if !bytes.Equal(data, original) {
					t.Fatal("decode or export mutated input")
				}
			})
		}
	}
}

func TestTGARLEMaximumPacketLengths(t *testing.T) {
	data := makeTGAHeader(11, 128, 2, 8, 0x20, 0, 0)
	data = append(data, 0xff, 7) // Maximum repeat packet: 128 pixels.
	data = append(data, 0x7f)    // Maximum raw packet: 128 distinct pixels.
	for i := 0; i < 128; i++ {
		data = append(data, byte(i))
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 128, 2) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 128; x++ {
			value := uint8(7)
			if y == 1 {
				value = uint8(x)
			}
			want := color.NRGBA{value, value, value, 255}
			if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
				t.Errorf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

func TestTGAPaletteOffsetAndImageID(t *testing.T) {
	data := makeTGAHeader(1, 2, 1, 8, 0x21, 2, 16)
	data[0] = 4
	binary.LittleEndian.PutUint16(data[3:5], 254)
	binary.LittleEndian.PutUint16(data[8:10], 30)
	binary.LittleEndian.PutUint16(data[10:12], 40)
	data = append(data, 'i', 'd', 0, 255)                 // ID bytes must not be read as palette data.
	data = binary.LittleEndian.AppendUint16(data, 0x7c00) // Transparent red at index 254.
	data = binary.LittleEndian.AppendUint16(data, 0x83e0) // Opaque green at index 255.
	data = append(data, 255, 254)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for x, want := range []color.NRGBA{{0, 255, 0, 255}, {255, 0, 0, 0}} {
		if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
			t.Errorf("pixel(%d,0)=%v, want %v", x, got, want)
		}
	}
}

func TestTGARejectsMalformedColorMapsAndImageID(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]byte)
		body   []byte
	}{
		{"missing image ID", func(h []byte) { h[0] = 10 }, nil},
		{"unsupported palette type", func(h []byte) { h[1] = 2 }, []byte{0, 0, 0, 0}},
		{"unsupported palette depth", func(h []byte) { h[7] = 8 }, []byte{0, 0, 0, 0}},
		{"truncated palette", nil, []byte{0, 0}},
		{"palette past index limit", func(h []byte) { binary.LittleEndian.PutUint16(h[3:5], 256) }, []byte{0, 0, 0, 0}},
		{"pixel outside palette", nil, []byte{0, 0, 0, 1}},
		{"missing palette", func(h []byte) { h[1] = 0; binary.LittleEndian.PutUint16(h[5:7], 0) }, []byte{0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeTGAHeader(1, 1, 1, 8, 0x20, 1, 24)
			if tc.change != nil {
				tc.change(data)
			}
			img, err := (Decoder{}).Decode(append(data, tc.body...))
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}
