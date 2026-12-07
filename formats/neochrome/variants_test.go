package neochrome

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestNEOAllPlanesPaletteLevelsAndScreenEdges(t *testing.T) {
	screen := make([]byte, 32000)
	// The first sixteen pixels use palette indices 0 through 15 in order.
	for plane, word := range []uint16{0x5555, 0x3333, 0x0f0f, 0x00ff} {
		binary.BigEndian.PutUint16(screen[plane*2:plane*2+2], word)
	}
	screen[10] = 0x80  // Next word group, plane 1.
	screen[14] = 0x80  // Next word group, plane 3: pixel 16 uses index 10.
	screen[164] = 0x80 // Next row, plane 2: pixel (0,1) uses index 4.
	for _, offset := range []int{31993, 31995, 31997, 31999} {
		screen[offset] = 1
	}
	palette := []uint16{0, 0x100, 0x200, 0x300, 0x400, 0x500, 0x600, 0x700, 0x010, 0x020, 0x040, 0x070, 0x001, 0x003, 0x007, 0x777}
	colors := []color.NRGBA{
		{0, 0, 0, 255}, {36, 0, 0, 255}, {72, 0, 0, 255}, {109, 0, 0, 255},
		{145, 0, 0, 255}, {182, 0, 0, 255}, {218, 0, 0, 255}, {255, 0, 0, 255},
		{0, 36, 0, 255}, {0, 72, 0, 255}, {0, 145, 0, 255}, {0, 255, 0, 255},
		{0, 0, 36, 255}, {0, 0, 109, 255}, {0, 0, 255, 255}, {255, 255, 255, 255},
	}
	data := makeNEOImage(0, palette, screen)
	original := bytes.Clone(data)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	encoded, err := picsetgo.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for name, decoded := range map[string]image.Image{"decoded": img.Image, "PNG": exported} {
		t.Run(name, func(t *testing.T) {
			if decoded.Bounds() != image.Rect(0, 0, 320, 200) {
				t.Fatalf("bounds=%v", decoded.Bounds())
			}
			for y := 0; y < 200; y++ {
				for x := 0; x < 320; x++ {
					want := color.NRGBA{A: 255}
					switch {
					case y == 0 && x < 16:
						want = colors[x]
					case y == 0 && x == 16:
						want = color.NRGBA{0, 145, 0, 255}
					case y == 1 && x == 0:
						want = color.NRGBA{145, 0, 0, 255}
					case y == 199 && x == 319:
						want = color.NRGBA{255, 255, 255, 255}
					}
					if got := color.NRGBAModel.Convert(decoded.At(x, y)); got != want {
						t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
		})
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode or export mutated input")
	}
}

func TestNEORejectsMalformedFiles(t *testing.T) {
	valid := makeNEOImage(0, nil, make([]byte, 32000))
	changed := func(offset int, value uint16) []byte {
		data := bytes.Clone(valid)
		binary.BigEndian.PutUint16(data[offset:offset+2], value)
		return data
	}
	for name, data := range map[string][]byte{
		"empty":                        nil,
		"short header":                 valid[:127],
		"missing screen":               valid[:128],
		"short screen":                 valid[:len(valid)-1],
		"extra data":                   append(bytes.Clone(valid), 0),
		"invalid flag":                 changed(0, 1),
		"unsupported compression flag": changed(0, 0x8000),
		"unsupported resolution":       changed(2, 3),
		"maximum resolution value":     changed(2, 0xffff),
	} {
		t.Run(name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}
