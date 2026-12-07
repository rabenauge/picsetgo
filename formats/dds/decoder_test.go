package dds

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestDecodeDDS32RGBA(t *testing.T) {
	data := buildDDS(2, 1, 32,
		0x00FF0000,
		0x0000FF00,
		0x000000FF,
		0xFF000000,
		[]byte{
			0x00, 0x00, 0xFF, 0xFF,
			0x00, 0xFF, 0x00, 0xFF,
		},
	)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "dds" {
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

func TestDecodeDDS24RGBDefaultsOpaque(t *testing.T) {
	data := buildDDS(1, 1, 24,
		0x00FF0000,
		0x0000FF00,
		0x000000FF,
		0,
		[]byte{0x20, 0x40, 0x80},
	)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want := color.RGBA{R: 0x80, G: 0x40, B: 0x20, A: 255}
	if got != want {
		t.Fatalf("pixel = %v, want %v", got, want)
	}
}

func TestDecodeDDSDXT1OpaquePalette(t *testing.T) {
	indices := [16]uint8{0, 1, 2, 3}
	data := buildDXT1DDS(4, 4, buildDXT1Block(0xf800, 0x001f, indices))

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["compression"] != "DXT1" {
		t.Fatalf("compression metadata = %#v, want DXT1", img.Meta["compression"])
	}
	want := []color.NRGBA{
		{R: 255, A: 255},
		{B: 255, A: 255},
		{R: 170, B: 85, A: 255},
		{R: 85, B: 170, A: 255},
	}
	for x := range want {
		if got := img.Image.(*image.NRGBA).NRGBAAt(x, 0); got != want[x] {
			t.Fatalf("pixel(%d, 0) = %v, want %v", x, got, want[x])
		}
	}
}

func TestDecodeDDSDXT1TransparentPaletteAndClippedEdges(t *testing.T) {
	indices := [16]uint8{0, 1, 2, 3, 3, 2, 1, 0}
	data := buildDXT1DDS(3, 2, buildDXT1Block(0x001f, 0xf800, indices))

	decoded, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	img := decoded.Image.(*image.NRGBA)
	if img.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Fatalf("bounds = %v, want 3x2", img.Bounds())
	}
	want := [][]color.NRGBA{
		{{B: 255, A: 255}, {R: 255, A: 255}, {R: 127, B: 127, A: 255}},
		{{}, {R: 127, B: 127, A: 255}, {R: 255, A: 255}},
	}
	for y := range want {
		for x := range want[y] {
			if got := img.NRGBAAt(x, y); got != want[y][x] {
				t.Fatalf("pixel(%d, %d) = %v, want %v", x, y, got, want[y][x])
			}
		}
	}
}

func TestDecodeDDSRejectsTruncatedDXT1Data(t *testing.T) {
	data := buildDXT1DDS(4, 4, []byte{0, 1, 2, 3, 4, 5, 6})
	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for truncated DXT1 data")
	}
}

func TestDecodeDDSRejectsUnsupportedBitCount(t *testing.T) {
	data := buildDDS(1, 1, 16,
		0x00007C00,
		0x000003E0,
		0x0000001F,
		0,
		[]byte{0x00, 0x00},
	)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for unsupported 16-bit DDS")
	}
}

func TestDecodeDDSRejectsOversizedDimensions(t *testing.T) {
	data := buildDDS(100_001, 1_001, 32,
		0x00FF0000,
		0x0000FF00,
		0x000000FF,
		0xFF000000,
		nil,
	)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded for oversized dimensions")
	}
}

func TestDecodeDDSRejectsMissingRGBMask(t *testing.T) {
	data := buildDDS(1, 1, 24,
		0,
		0x0000FF00,
		0x000000FF,
		0,
		[]byte{0x20, 0x40, 0x80},
	)

	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode succeeded with missing red mask")
	}
}

func TestDecodeDDSRejectsUnsupportedFourCC(t *testing.T) {
	for _, fourCC := range []string{"DX11", "????"} {
		data := buildAlphaDDS(fourCC, 1, 1, make([]byte, 16))
		if _, err := (Decoder{}).Decode(data); err == nil {
			t.Fatalf("Decode succeeded for unsupported DDS compression %q", fourCC)
		}
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Fatalf("DecodeConfig succeeded for unsupported DDS compression %q", fourCC)
		}
	}
}

func buildDDS(width, height int, bitCount uint32, rMask, gMask, bMask, aMask uint32, pixels []byte) []byte {
	hdr := make([]byte, 128)
	copy(hdr[0:4], []byte("DDS "))
	binary.LittleEndian.PutUint32(hdr[4:8], 124)
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(height))
	binary.LittleEndian.PutUint32(hdr[16:20], uint32(width))

	binary.LittleEndian.PutUint32(hdr[76:80], 32)
	binary.LittleEndian.PutUint32(hdr[80:84], 0x40)
	binary.LittleEndian.PutUint32(hdr[88:92], bitCount)
	binary.LittleEndian.PutUint32(hdr[92:96], rMask)
	binary.LittleEndian.PutUint32(hdr[96:100], gMask)
	binary.LittleEndian.PutUint32(hdr[100:104], bMask)
	binary.LittleEndian.PutUint32(hdr[104:108], aMask)

	return append(hdr, pixels...)
}

func buildDXT1DDS(width, height int, blocks []byte) []byte {
	hdr := make([]byte, 128)
	copy(hdr[0:4], "DDS ")
	binary.LittleEndian.PutUint32(hdr[4:8], 124)
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(height))
	binary.LittleEndian.PutUint32(hdr[16:20], uint32(width))
	binary.LittleEndian.PutUint32(hdr[20:24], uint32(len(blocks)))
	binary.LittleEndian.PutUint32(hdr[76:80], 32)
	binary.LittleEndian.PutUint32(hdr[80:84], 0x04)
	copy(hdr[84:88], "DXT1")
	return append(hdr, blocks...)
}

func buildDXT1Block(color0, color1 uint16, indices [16]uint8) []byte {
	block := make([]byte, 8)
	binary.LittleEndian.PutUint16(block[0:2], color0)
	binary.LittleEndian.PutUint16(block[2:4], color1)
	var packed uint32
	for pixel, index := range indices {
		packed |= uint32(index&0x03) << uint(pixel*2)
	}
	binary.LittleEndian.PutUint32(block[4:8], packed)
	return block
}
