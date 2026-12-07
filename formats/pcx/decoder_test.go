package pcx

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestDecodeIndexed8PCX(t *testing.T) {
	header := makePCXHeader(3, 1, 8, 1, 4, 1, nil)
	raster := []byte{0x00, 0x01, 0xc1, 0xc0, 0x02}
	palette := makeVGAPalette()
	palette[1*3+0] = 10
	palette[1*3+1] = 20
	palette[1*3+2] = 30
	palette[2*3+0] = 40
	palette[2*3+1] = 50
	palette[2*3+2] = 60
	palette[192*3+0] = 70
	palette[192*3+1] = 80
	palette[192*3+2] = 90
	data := append(append(header, raster...), append([]byte{0x0c}, palette...)...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "pcx" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Meta["mode"] != "indexed-8" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	checks := []struct {
		x    int
		want color.RGBA
	}{
		{1, color.RGBA{10, 20, 30, 255}},
		{2, color.RGBA{70, 80, 90, 255}},
		{3, color.RGBA{40, 50, 60, 255}},
	}
	for _, c := range checks {
		got := color.RGBAModel.Convert(img.Image.At(c.x, 0)).(color.RGBA)
		if got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodeRGB24PCX(t *testing.T) {
	header := makePCXHeader(5, 1, 8, 3, 2, 1, nil)
	raster := []byte{10, 20, 30, 40, 50, 60}
	data := append(header, raster...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "rgb-24" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	want := color.RGBA{20, 40, 60, 255}
	if got != want {
		t.Fatalf("pixel 1 = %#v, want %#v", got, want)
	}
}

func TestDecodeMono1PCX(t *testing.T) {
	pal := [][3]byte{{0, 0, 0}, {255, 255, 255}}
	header := makePCXHeader(2, 1, 1, 1, 8, 1, pal)
	data := append(header, 0b10100000, 0x00)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "monochrome-1" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want := color.RGBA{255, 255, 255, 255}
	if got != want {
		t.Fatalf("pixel 0 = %#v, want %#v", got, want)
	}
}

func TestDecodePlanar4PCX(t *testing.T) {
	pal := testPalette16()
	header := makePCXHeader(3, 1, 1, 4, 8, 1, pal)
	raster := []byte{
		0b10100000, 0x00, // plane 0
		0b01100000, 0x00, // plane 1
		0b00000000, 0x00, // plane 2
		0xc1, 0b11100000, 0x00, // plane 3
	}
	data := append(header, raster...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "indexed-16-planar" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}

	checks := []struct {
		x    int
		want color.RGBA
	}{
		{0, color.RGBA{90, 91, 92, 255}},
		{1, color.RGBA{100, 101, 102, 255}},
		{2, color.RGBA{110, 111, 112, 255}},
		{3, color.RGBA{0, 1, 2, 255}},
	}
	for _, c := range checks {
		got := color.RGBAModel.Convert(img.Image.At(c.x, 0)).(color.RGBA)
		if got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodePlanar2PCX(t *testing.T) {
	pal := testPalette16()
	header := makePCXHeader(3, 1, 1, 2, 8, 1, pal)
	raster := []byte{
		0b10100000, 0x00, // plane 0
		0b01100000, 0x00, // plane 1
	}
	data := append(header, raster...)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "indexed-4-planar" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}

	checks := []struct {
		x    int
		want color.RGBA
	}{
		{0, color.RGBA{10, 11, 12, 255}},
		{1, color.RGBA{20, 21, 22, 255}},
		{2, color.RGBA{30, 31, 32, 255}},
		{3, color.RGBA{0, 1, 2, 255}},
	}
	for _, c := range checks {
		got := color.RGBAModel.Convert(img.Image.At(c.x, 0)).(color.RGBA)
		if got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodePacked4PCX(t *testing.T) {
	pal := testPalette16()
	header := makePCXHeader(3, 1, 4, 1, 4, 1, pal)
	data := append(header, 0x12, 0x3f)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "indexed-16-packed" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}

	checks := []struct {
		x    int
		want color.RGBA
	}{
		{0, color.RGBA{10, 11, 12, 255}},
		{1, color.RGBA{20, 21, 22, 255}},
		{2, color.RGBA{30, 31, 32, 255}},
		{3, color.RGBA{150, 151, 152, 255}},
	}
	for _, c := range checks {
		got := color.RGBAModel.Convert(img.Image.At(c.x, 0)).(color.RGBA)
		if got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodePacked2PCX(t *testing.T) {
	pal := testPalette16()
	header := makePCXHeader(3, 1, 2, 1, 4, 1, pal)
	data := append(header, 0b00011011, 0x00)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "indexed-4-packed" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}

	for x, want := range []color.RGBA{
		{0, 1, 2, 255},
		{10, 11, 12, 255},
		{20, 21, 22, 255},
		{30, 31, 32, 255},
	} {
		got := color.RGBAModel.Convert(img.Image.At(x, 0)).(color.RGBA)
		if got != want {
			t.Fatalf("pixel %d = %#v, want %#v", x, got, want)
		}
	}
}

func makePCXHeader(version, encoding, bitsPerPixel, planes, width, height int, palette16 [][3]byte) []byte {
	h := make([]byte, headerSize)
	h[0] = 0x0a
	h[1] = byte(version)
	h[2] = byte(encoding)
	h[3] = byte(bitsPerPixel)
	binary.LittleEndian.PutUint16(h[8:10], uint16(width-1))
	binary.LittleEndian.PutUint16(h[10:12], uint16(height-1))
	for i, c := range palette16 {
		if i >= 16 {
			break
		}
		copy(h[16+i*3:16+i*3+3], c[:])
	}
	h[65] = byte(planes)
	bytesPerLine := (width*bitsPerPixel + 7) / 8
	if bytesPerLine%2 == 1 {
		bytesPerLine++
	}
	binary.LittleEndian.PutUint16(h[66:68], uint16(bytesPerLine))
	binary.LittleEndian.PutUint16(h[68:70], 1)
	return h
}

func testPalette16() [][3]byte {
	pal := make([][3]byte, 16)
	for i := range pal {
		pal[i] = [3]byte{byte(i * 10), byte(i*10 + 1), byte(i*10 + 2)}
	}
	return pal
}

func makeVGAPalette() []byte {
	pal := make([]byte, 768)
	for i := 0; i < 256; i++ {
		pal[i*3+0] = byte(i)
		pal[i*3+1] = byte(i)
		pal[i*3+2] = byte(i)
	}
	return pal
}
