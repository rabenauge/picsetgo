package dds

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeDDSPaddedRows(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		depth, pitch, alphaMask uint32
		pixels                  []byte
		want                    []color.NRGBA
	}{
		{"24 bit", 24, 4, 0, []byte{0, 0, 255, 99, 0, 255, 0, 77}, []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}}},
		{"32 bit alpha", 32, 8, 0xff000000, []byte{30, 20, 10, 128, 99, 99, 99, 99, 60, 50, 40, 0, 77, 77, 77, 77}, []color.NRGBA{{10, 20, 30, 128}, {40, 50, 60, 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildDDS(1, 2, tc.depth, 0xff0000, 0xff00, 0xff, tc.alphaMask, tc.pixels)
			binary.LittleEndian.PutUint32(data[8:12], 0x100f) // DDSD_PITCH and mandatory flags.
			binary.LittleEndian.PutUint32(data[20:24], tc.pitch)
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for y, want := range tc.want {
				if got := color.NRGBAModel.Convert(img.Image.At(0, y)); got != want {
					t.Errorf("pixel(0,%d)=%v, want %v", y, got, want)
				}
			}
			encoded, err := picsetgo.EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			out, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for y, want := range tc.want {
				if got := color.NRGBAModel.Convert(out.At(0, y)); got != want {
					t.Errorf("PNG pixel(0,%d)=%v, want %v", y, got, want)
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode or export mutated input")
			}
		})
	}
}

func TestDecodeDDSIgnoresPitchWithoutFlag(t *testing.T) {
	data := buildDDS(1, 2, 24, 0xff0000, 0xff00, 0xff, 0, []byte{0, 0, 255, 0, 255, 0})
	binary.LittleEndian.PutUint32(data[20:24], 0xffffffff)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for y, want := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}} {
		if got := color.NRGBAModel.Convert(img.Image.At(0, y)); got != want {
			t.Errorf("pixel(0,%d)=%v, want %v", y, got, want)
		}
	}
}

func TestDecodeDDSRejectsInvalidPitch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pitch  uint32
		pixels []byte
	}{
		{"zero pitch", 0, make([]byte, 8)},
		{"pitch shorter than pixels", 2, make([]byte, 8)},
		{"pitch over allocation limit", 536870913, make([]byte, 8)},
		{"total rows over allocation limit", 268435457, make([]byte, 8)},
		{"maximum pitch", 0xffffffff, make([]byte, 8)},
		{"missing final padding", 4, make([]byte, 7)},
		{"missing second row", 4, make([]byte, 6)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildDDS(1, 2, 24, 0xff0000, 0xff00, 0xff, 0, tc.pixels)
			binary.LittleEndian.PutUint32(data[8:12], 0x100f)
			binary.LittleEndian.PutUint32(data[20:24], tc.pitch)
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}
