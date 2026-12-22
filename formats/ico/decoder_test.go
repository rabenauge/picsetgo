package ico

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func iconEntry(width, height, depth int, payload []byte) []byte {
	data := make([]byte, 22+len(payload))
	binary.LittleEndian.PutUint16(data[2:4], 1)
	binary.LittleEndian.PutUint16(data[4:6], 1)
	data[6], data[7] = byte(width), byte(height)
	binary.LittleEndian.PutUint16(data[10:12], 1)
	binary.LittleEndian.PutUint16(data[12:14], uint16(depth))
	binary.LittleEndian.PutUint32(data[14:18], uint32(len(payload)))
	binary.LittleEndian.PutUint32(data[18:22], 22)
	copy(data[22:], payload)
	return data
}

func dib(width, height, depth int, palette, pixels, mask []byte) []byte {
	b := make([]byte, 40)
	binary.LittleEndian.PutUint32(b[:4], 40)
	binary.LittleEndian.PutUint32(b[4:8], uint32(width))
	binary.LittleEndian.PutUint32(b[8:12], uint32(height*2))
	binary.LittleEndian.PutUint16(b[12:14], 1)
	binary.LittleEndian.PutUint16(b[14:16], uint16(depth))
	if len(palette) != 0 {
		binary.LittleEndian.PutUint32(b[32:36], uint32(len(palette)/4))
	}
	b = append(b, palette...)
	b = append(b, pixels...)
	return append(b, mask...)
}

func TestPalettedDIBAndMask(t *testing.T) {
	// Bottom row: blue, red. Top row: red, blue; top-right is transparent.
	payload := dib(2, 2, 8,
		[]byte{0, 0, 255, 0, 255, 0, 0, 0},
		[]byte{1, 0, 0, 0, 0, 1, 0, 0},
		[]byte{0, 0, 0, 0, 0x40, 0, 0, 0})
	decoded, err := (Decoder{}).Decode(iconEntry(2, 2, 8, payload))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded.Image.(*image.NRGBA)
	if decoded.Format != "ico" || decoded.Meta["imageCount"] != 1 {
		t.Fatalf("metadata: %+v", decoded)
	}
	want := [][]color.NRGBA{
		{{R: 255, A: 255}, {B: 255, A: 0}},
		{{B: 255, A: 255}, {R: 255, A: 255}},
	}
	for y := range want {
		for x := range want[y] {
			if got := img.NRGBAAt(x, y); got != want[y][x] {
				t.Fatalf("pixel(%d,%d)=%v want %v", x, y, got, want[y][x])
			}
		}
	}
}

func TestDIB32AlphaAndLegacyMask(t *testing.T) {
	payload := dib(2, 1, 32, nil,
		[]byte{10, 20, 30, 128, 40, 50, 60, 255},
		[]byte{0x40, 0, 0, 0})
	decoded, err := (Decoder{}).Decode(iconEntry(2, 1, 32, payload))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded.Image.(*image.NRGBA)
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{R: 30, G: 20, B: 10, A: 128}) {
		t.Fatalf("alpha pixel = %v", got)
	}
	if got := img.NRGBAAt(1, 0); got.A != 0 {
		t.Fatalf("masked pixel = %v", got)
	}
}

func TestDIB32ZeroAlphaUsesMask(t *testing.T) {
	payload := dib(2, 1, 32, nil,
		[]byte{0, 0, 255, 0, 0, 255, 0, 0},
		[]byte{0x40, 0, 0, 0})
	decoded, err := (Decoder{}).Decode(iconEntry(2, 1, 32, payload))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded.Image.(*image.NRGBA)
	if img.NRGBAAt(0, 0).A != 255 || img.NRGBAAt(1, 0).A != 0 {
		t.Fatalf("mask alpha = %v, %v", img.NRGBAAt(0, 0), img.NRGBAAt(1, 0))
	}
}

func TestPackedDIBPixels(t *testing.T) {
	for _, tc := range []struct {
		depth int
		pixel byte
	}{
		{1, 0x80},
		{4, 0x10},
	} {
		t.Run(string(rune('0'+tc.depth)), func(t *testing.T) {
			payload := dib(2, 1, tc.depth,
				[]byte{0, 0, 0, 0, 0, 0, 255, 0},
				[]byte{tc.pixel, 0, 0, 0}, []byte{0, 0, 0, 0})
			decoded, err := (Decoder{}).Decode(iconEntry(2, 1, tc.depth, payload))
			if err != nil {
				t.Fatal(err)
			}
			img := decoded.Image.(*image.NRGBA)
			if img.NRGBAAt(0, 0).R != 255 || img.NRGBAAt(1, 0).R != 0 {
				t.Fatalf("packed pixels = %v, %v", img.NRGBAAt(0, 0), img.NRGBAAt(1, 0))
			}
		})
	}
}

func TestPNGAndLargestEntry(t *testing.T) {
	pngImage := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	pngImage.SetNRGBA(1, 1, color.NRGBA{R: 42, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, pngImage); err != nil {
		t.Fatal(err)
	}
	small := dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, []byte{0, 0, 0, 0})
	data := make([]byte, 6+2*16)
	binary.LittleEndian.PutUint16(data[2:4], 1)
	binary.LittleEndian.PutUint16(data[4:6], 2)
	data[6], data[7] = 1, 1
	binary.LittleEndian.PutUint16(data[12:14], 24)
	binary.LittleEndian.PutUint32(data[14:18], uint32(len(small)))
	binary.LittleEndian.PutUint32(data[18:22], uint32(len(data)))
	data[22], data[23] = 3, 2
	binary.LittleEndian.PutUint16(data[28:30], 32)
	binary.LittleEndian.PutUint32(data[30:34], uint32(buf.Len()))
	binary.LittleEndian.PutUint32(data[34:38], uint32(len(data)+len(small)))
	data = append(data, small...)
	data = append(data, buf.Bytes()...)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != pngImage.Bounds() || decoded.Meta["imageCount"] != 2 {
		t.Fatalf("selected wrong image: %+v", decoded)
	}
	if got := color.NRGBAModel.Convert(decoded.Image.At(1, 1)).(color.NRGBA); got.R != 42 {
		t.Fatalf("PNG pixel = %v", got)
	}
}

func TestMalformedICO(t *testing.T) {
	valid := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, []byte{0, 0, 0, 0}))
	cases := map[string][]byte{
		"short directory": valid[:15],
		"bad offset":      append([]byte(nil), valid...),
		"short mask":      iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, nil)),
		"bad height":      iconEntry(1, 1, 24, dib(1, 2, 24, nil, make([]byte, 8), make([]byte, 8))),
	}
	binary.LittleEndian.PutUint32(cases["bad offset"][18:22], 0xffffffff)
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(data); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestFallsBackToSmallerValidImage(t *testing.T) {
	small := dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, []byte{0, 0, 0, 0})
	data := make([]byte, 38)
	binary.LittleEndian.PutUint16(data[2:4], 1)
	binary.LittleEndian.PutUint16(data[4:6], 2)
	data[6], data[7] = 2, 2
	binary.LittleEndian.PutUint16(data[12:14], 32)
	binary.LittleEndian.PutUint32(data[14:18], 2)
	binary.LittleEndian.PutUint32(data[18:22], 38)
	data[22], data[23] = 1, 1
	binary.LittleEndian.PutUint16(data[28:30], 24)
	binary.LittleEndian.PutUint32(data[30:34], uint32(len(small)))
	binary.LittleEndian.PutUint32(data[34:38], 40)
	data = append(data, 0, 0)
	data = append(data, small...)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 1, 1) {
		t.Fatalf("selected bounds = %v", decoded.Bounds())
	}
	r := decoded.ImportReport(data)
	if len(r.Findings) != 1 || r.Findings[0].Code != "collection_subset" || r.Source.Width != 1 {
		t.Fatal(r, r.Source)
	}
}
