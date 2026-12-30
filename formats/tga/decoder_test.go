package tga

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeUncompressedTruecolorBottomOrigin(t *testing.T) {
	data := makeTGAHeader(2, 2, 2, 24, 0x00, 0, 0)
	data = append(data,
		255, 0, 0, // source bottom-left => output (0,1): blue
		0, 255, 0, // source bottom-right => output (1,1): green
		0, 0, 255, // source top-left => output (0,0): red
		255, 255, 255, // source top-right => output (1,0): white
	)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "tga" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Meta["origin"] != "bottom-left" {
		t.Fatalf("origin = %v", img.Meta["origin"])
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want := color.RGBA{255, 0, 0, 255}
	if got != want {
		t.Fatalf("pixel 0,0 = %#v, want %#v", got, want)
	}
}

func TestDecodeRLETruecolorTopOrigin(t *testing.T) {
	data := makeTGAHeader(10, 3, 1, 24, 0x20, 0, 0)
	data = append(data,
		0x81, 0, 0, 255, // two red pixels
		0x00, 0, 255, 0, // one green pixel
	)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["compressed"] != true {
		t.Fatalf("compressed = %v", img.Meta["compressed"])
	}
	got := color.RGBAModel.Convert(img.Image.At(2, 0)).(color.RGBA)
	want := color.RGBA{0, 255, 0, 255}
	if got != want {
		t.Fatalf("pixel 2,0 = %#v, want %#v", got, want)
	}
}

func TestDecodeColorMappedTGA(t *testing.T) {
	data := makeTGAHeader(1, 3, 1, 8, 0x20, 3, 24)
	data = append(data,
		0, 0, 0, // color 0 black
		30, 20, 10, // color 1 RGB 10,20,30
		60, 50, 40, // color 2 RGB 40,50,60
		1, 2, 1,
	)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "indexed-8" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	want := color.RGBA{40, 50, 60, 255}
	if got != want {
		t.Fatalf("pixel 1,0 = %#v, want %#v", got, want)
	}
}

func TestDecodeGrayscaleAlphaTGA(t *testing.T) {
	data := makeTGAHeader(3, 1, 1, 16, 0x28, 0, 0)
	data = append(data, 100, 128)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "grayscale-16" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.NRGBAModel.Convert(img.Image.At(0, 0)).(color.NRGBA)
	want := color.NRGBA{100, 100, 100, 128}
	if got != want {
		t.Fatalf("pixel 0,0 = %#v, want %#v", got, want)
	}
}

func TestDecodeTruecolor16TGA(t *testing.T) {
	data := makeTGAHeader(2, 1, 1, 16, 0x21, 0, 0)
	pixel := uint16(0x8000 | 0x7c00) // opaque full red
	data = binary.LittleEndian.AppendUint16(data, pixel)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want := color.RGBA{255, 0, 0, 255}
	if got != want {
		t.Fatalf("pixel 0,0 = %#v, want %#v", got, want)
	}
}

func makeTGAHeader(imageType byte, width, height int, depth byte, descriptor byte, colorMapLength int, colorMapDepth byte) []byte {
	h := make([]byte, headerSize)
	if colorMapLength > 0 {
		h[1] = 1
	}
	h[2] = imageType
	binary.LittleEndian.PutUint16(h[5:7], uint16(colorMapLength))
	h[7] = colorMapDepth
	binary.LittleEndian.PutUint16(h[12:14], uint16(width))
	binary.LittleEndian.PutUint16(h[14:16], uint16(height))
	h[16] = depth
	h[17] = descriptor
	return h
}

func TestTrueColorRowOrder(t *testing.T) {
	for _, depth := range []uint8{24, 32} {
		for _, origin := range []uint8{0, 0x10, 0x20, 0x30} {
			const w, h = 17, 3
			data := makeTGAHeader(2, w, h, depth, origin, 0, 0)
			for i := range w * h {
				data = append(data, byte(i), 51, 208)
				if depth == 32 {
					data = append(data, byte(i+7))
				}
			}
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for i := range w * h {
				x, y := i%w, i/w
				if origin&0x10 != 0 {
					x = w - 1 - x
				}
				if origin&0x20 == 0 {
					y = h - 1 - y
				}
				a := uint8(255)
				if depth == 32 {
					a = byte(i + 7)
				}
				if c := img.At(x, y); c != (color.NRGBA{208, 51, byte(i), a}) {
					t.Fatalf("%d-bit origin %x, (%d,%d) = %v", depth, origin, x, y, c)
				}
			}
		}
	}
}
