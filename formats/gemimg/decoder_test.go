package gemimg

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeGEMIMG(t *testing.T) {
	header := make([]byte, 4)
	binary.BigEndian.PutUint16(header[0:2], 16)
	binary.BigEndian.PutUint16(header[2:4], 2)

	palette := make([]byte, 48)
	for i := 0; i < 16; i++ {
		palette[i*3] = byte(i * 4)
		palette[i*3+1] = byte(i * 4)
		palette[i*3+2] = byte(i * 4)
	}

	pixelIndices := []uint8{
		0, 1, 2, 3, 4, 5, 6, 7,
		8, 9, 10, 11, 12, 13, 14, 15,
		15, 14, 13, 12, 11, 10, 9, 8,
		7, 6, 5, 4, 3, 2, 1, 0,
	}

	planeRowBytes := 2
	data := append(header, palette...)
	for y := 0; y < 2; y++ {
		for plane := 0; plane < 4; plane++ {
			row := make([]byte, planeRowBytes)
			for x := 0; x < 16; x++ {
				if pixelIndices[y*16+x]&(1<<uint(plane)) != 0 {
					row[x/8] |= 1 << (7 - uint(x%8))
				}
			}
			data = append(data, row...)
		}
	}

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "gemimg" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 2 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}

	for y := 0; y < 2; y++ {
		for x := 0; x < 16; x++ {
			got := color.RGBAModel.Convert(img.Image.At(x, y)).(color.RGBA)
			expectedValue := normalizeChannel(byte(pixelIndices[y*16+x] * 4))
			if got.R != expectedValue || got.G != expectedValue || got.B != expectedValue {
				t.Fatalf("pixel(%d,%d) = %v, want %d", x, y, got, expectedValue)
			}
		}
	}
}
