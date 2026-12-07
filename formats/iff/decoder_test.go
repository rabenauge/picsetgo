package iff

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecode24BitILBMFixture(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/iff/24.iff")
	if err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got := img.Image.Bounds(); got.Dx() != 455 || got.Dy() != 341 {
		t.Fatalf("bounds = %v, want 455x341", got)
	}
	if got := img.Meta["mode"]; got != "truecolor-24" {
		t.Fatalf("mode = %v, want truecolor-24", got)
	}
	for _, tc := range []struct {
		x, y int
		want color.RGBA
	}{
		{x: 0, y: 0, want: color.RGBA{R: 54, G: 54, B: 32, A: 255}},
		{x: 100, y: 100, want: color.RGBA{R: 96, G: 91, B: 66, A: 255}},
		{x: 227, y: 170, want: color.RGBA{R: 205, G: 194, B: 191, A: 255}},
	} {
		got := color.RGBAModel.Convert(img.Image.At(tc.x, tc.y)).(color.RGBA)
		if got != tc.want {
			t.Errorf("pixel (%d,%d) = %#v, want %#v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestDecodeVDATCompressedILBMFixture(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/iff/ANIMALS.IFF")
	if err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got := img.Image.Bounds(); got.Dx() != 320 || got.Dy() != 200 {
		t.Fatalf("bounds = %v, want 320x200", got)
	}
	if got := img.Meta["compression"]; got != 2 {
		t.Fatalf("compression = %v, want 2", got)
	}
	for _, tc := range []struct {
		x, y int
		want color.RGBA
	}{
		{x: 0, y: 0, want: color.RGBA{R: 110, G: 146, B: 73, A: 255}},
		{x: 83, y: 2, want: color.RGBA{A: 255}},
		{x: 100, y: 50, want: color.RGBA{R: 73, G: 37, A: 255}},
		{x: 150, y: 150, want: color.RGBA{A: 255}},
	} {
		got := color.RGBAModel.Convert(img.Image.At(tc.x, tc.y)).(color.RGBA)
		if got != tc.want {
			t.Errorf("pixel (%d,%d) = %#v, want %#v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestDecodeANIM5Fixture(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/iff/Tie.iff")
	if err != nil {
		t.Fatal(err)
	}

	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "anim" {
		t.Fatalf("format = %q, want anim", img.Format)
	}
	if got := img.Image.Bounds(); got.Dx() != 352 || got.Dy() != 290 {
		t.Fatalf("bounds = %v, want 352x290", got)
	}
	if got := len(img.Frames); got != 51 {
		t.Fatalf("frame count = %d, want 51", got)
	}
	if got := img.Frames[1].Delay; got != 3 {
		t.Fatalf("frame 1 delay = %d, want 3 hundredths of a second", got)
	}
	for _, tc := range []struct {
		frame int
		x, y  int
		want  color.RGBA
	}{
		{frame: 0, x: 188, y: 0, want: color.RGBA{A: 255}},
		{frame: 1, x: 188, y: 0, want: color.RGBA{R: 208, G: 208, B: 208, A: 255}},
		{frame: 2, x: 188, y: 0, want: color.RGBA{R: 80, G: 80, B: 80, A: 255}},
	} {
		got := color.RGBAModel.Convert(img.Frames[tc.frame].Image.At(tc.x, tc.y)).(color.RGBA)
		if got != tc.want {
			t.Errorf("frame %d pixel (%d,%d) = %#v, want %#v", tc.frame, tc.x, tc.y, got, tc.want)
		}
	}
}

func TestDecodeTinyUncompressedILBM(t *testing.T) {
	data := makeTinyILBM(t)
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "ilbm" {
		t.Fatalf("format = %q", img.Format)
	}
	b := img.Image.Bounds()
	if b.Dx() != 8 || b.Dy() != 1 {
		t.Fatalf("bounds = %v", b)
	}
	got := img.Image.At(0, 0)
	want := color.RGBA{255, 255, 255, 255}
	if got != want {
		t.Fatalf("pixel 0 = %#v, want %#v", got, want)
	}
}

func makeTinyILBM(t *testing.T) []byte {
	t.Helper()
	var chunks bytes.Buffer
	writeChunk := func(id string, payload []byte) {
		chunks.WriteString(id)
		_ = binary.Write(&chunks, binary.BigEndian, uint32(len(payload)))
		chunks.Write(payload)
		if len(payload)%2 == 1 {
			chunks.WriteByte(0)
		}
	}

	bmhd := []byte{
		0, 8, // width
		0, 1, // height
		0, 0, 0, 0, // x/y
		1,    // planes
		0,    // masking
		0,    // compression
		0,    // pad
		0, 0, // transparent
		10, 10, // aspect
		0, 8, 0, 1, // page size
	}
	writeChunk("BMHD", bmhd)
	writeChunk("CMAP", []byte{0, 0, 0, 255, 255, 255})
	writeChunk("BODY", []byte{0b10101010, 0x00}) // row padded to 16-bit word

	var out bytes.Buffer
	out.WriteString("FORM")
	_ = binary.Write(&out, binary.BigEndian, uint32(4+chunks.Len()))
	out.WriteString("ILBM")
	out.Write(chunks.Bytes())
	return out.Bytes()
}

func TestDecodeEHBILBM(t *testing.T) {
	body := make([]byte, 6*2)
	body[5*2] = 0x80 // pixel 0: bitplane 5 set => index 32, half-brite color 0
	data := makeILBMForTest(t, 8, 1, 6, 0x0080, []byte{255, 128, 64}, body)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "ehb" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want := color.RGBA{127, 64, 32, 255}
	if got != want {
		t.Fatalf("pixel 0 = %#v, want %#v", got, want)
	}
}

func TestDecodeHAM6ILBM(t *testing.T) {
	body := make([]byte, 6*2)
	setPixelValue(body, 2, 6, 0, 1)  // control 00, data 1: palette color 1
	setPixelValue(body, 2, 6, 1, 31) // control 01, data 15: modify blue to full intensity
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
	}
	data := makeILBMForTest(t, 8, 1, 6, 0x0800, cmap, body)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "ham" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got0 := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	want0 := color.RGBA{10, 20, 30, 255}
	if got0 != want0 {
		t.Fatalf("pixel 0 = %#v, want %#v", got0, want0)
	}
	got1 := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	want1 := color.RGBA{10, 20, 255, 255}
	if got1 != want1 {
		t.Fatalf("pixel 1 = %#v, want %#v", got1, want1)
	}
}

func TestDecodeHAM8ILBM(t *testing.T) {
	body := make([]byte, 8*2)
	setPixelValue(body, 2, 8, 0, 1)   // control 00, data 1: palette color 1
	setPixelValue(body, 2, 8, 1, 191) // control 10, data 63: modify red to full intensity
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
	}
	data := makeILBMForTest(t, 8, 1, 8, 0x0800, cmap, body)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["mode"] != "ham" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	got := color.RGBAModel.Convert(img.Image.At(1, 0)).(color.RGBA)
	want := color.RGBA{255, 20, 30, 255}
	if got != want {
		t.Fatalf("pixel 1 = %#v, want %#v", got, want)
	}
}

func TestDecodePBM(t *testing.T) {
	body := []byte{1, 2, 3, 0} // three pixels plus word-alignment pad byte
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
		40, 50, 60,
		70, 80, 90,
	}
	data := makeIFFBitmapForTest(t, "PBM ", 3, 1, 8, 0, 0, cmap, body)

	img, err := PBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "pbm" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Meta["mode"] != "chunky-paletted" {
		t.Fatalf("mode = %v", img.Meta["mode"])
	}
	for x, want := range []color.RGBA{
		{10, 20, 30, 255},
		{40, 50, 60, 255},
		{70, 80, 90, 255},
	} {
		got := color.RGBAModel.Convert(img.Image.At(x, 0)).(color.RGBA)
		if got != want {
			t.Fatalf("pixel %d = %#v, want %#v", x, got, want)
		}
	}
}

func TestDecodeCompressedPBM(t *testing.T) {
	body := []byte{3, 1, 2, 3, 4} // ByteRun1 literal: copy four row bytes
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
		40, 50, 60,
		70, 80, 90,
		100, 110, 120,
	}
	data := makeIFFBitmapForTest(t, "PBM ", 4, 1, 8, 0, 1, cmap, body)

	img, err := PBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	got := color.RGBAModel.Convert(img.Image.At(3, 0)).(color.RGBA)
	want := color.RGBA{100, 110, 120, 255}
	if got != want {
		t.Fatalf("pixel 3 = %#v, want %#v", got, want)
	}
}

func TestDecodeILBMMaskPlaneAlphaAndStride(t *testing.T) {
	body := []byte{
		0x80, 0x00, // row 0 plane 0: pixel 0 uses color 1
		0x80, 0x00, // row 0 mask: pixel 0 opaque
		0x80, 0x00, // row 1 plane 0: pixel 0 uses color 1
		0x00, 0x00, // row 1 mask: pixel 0 transparent
	}
	cmap := []byte{0, 0, 0, 255, 255, 255}
	data := makeIFFBitmapForTestWithMasking(t, "ILBM", 8, 2, 1, 1, 0, 0, 0, cmap, body)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["masking"] != 1 {
		t.Fatalf("masking = %v", img.Meta["masking"])
	}
	gotOpaque := color.NRGBAModel.Convert(img.Image.At(0, 0)).(color.NRGBA)
	if gotOpaque != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("pixel(0,0) = %#v", gotOpaque)
	}
	gotTransparent := color.NRGBAModel.Convert(img.Image.At(0, 1)).(color.NRGBA)
	if gotTransparent.A != 0 {
		t.Fatalf("pixel(0,1) alpha = %d, want 0", gotTransparent.A)
	}
}

func TestDecodePBMTransparentColorAlpha(t *testing.T) {
	body := []byte{1, 2, 0, 0}
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
		40, 50, 60,
	}
	data := makeIFFBitmapForTestWithMasking(t, "PBM ", 2, 1, 8, 2, 2, 0, 0, cmap, body)

	img, err := PBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	gotOpaque := color.NRGBAModel.Convert(img.Image.At(0, 0)).(color.NRGBA)
	if gotOpaque != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("pixel(0,0) = %#v", gotOpaque)
	}
	gotTransparent := color.NRGBAModel.Convert(img.Image.At(1, 0)).(color.NRGBA)
	if gotTransparent.A != 0 {
		t.Fatalf("pixel(1,0) alpha = %d, want 0", gotTransparent.A)
	}
}

func TestDecodePBMMaskPlaneAlpha(t *testing.T) {
	body := []byte{
		1, 2, // chunky pixels
		0x80, 0x00, // mask: pixel 0 opaque, pixel 1 transparent
	}
	cmap := []byte{
		0, 0, 0,
		10, 20, 30,
		40, 50, 60,
	}
	data := makeIFFBitmapForTestWithMasking(t, "PBM ", 2, 1, 8, 1, 0, 0, 0, cmap, body)

	img, err := PBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	gotOpaque := color.NRGBAModel.Convert(img.Image.At(0, 0)).(color.NRGBA)
	if gotOpaque != (color.NRGBA{R: 10, G: 20, B: 30, A: 255}) {
		t.Fatalf("pixel(0,0) = %#v", gotOpaque)
	}
	gotTransparent := color.NRGBAModel.Convert(img.Image.At(1, 0)).(color.NRGBA)
	if gotTransparent.A != 0 {
		t.Fatalf("pixel(1,0) alpha = %d, want 0", gotTransparent.A)
	}
}

func TestDecodeACBMContiguousPlanes(t *testing.T) {
	body := []byte{
		0x80, 0x00, // plane 0 row 0: pixel 0 index bit 0
		0x00, 0x00, // plane 0 row 1
		0x00, 0x00, // plane 1 row 0
		0x80, 0x00, // plane 1 row 1: pixel 0 index bit 1
	}
	cmap := []byte{
		0, 0, 0,
		255, 0, 0,
		0, 255, 0,
		0, 0, 255,
	}
	data := makeIFFBitmapForTest(t, "ACBM", 8, 2, 2, 0, 0, cmap, body)

	img, err := ACBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "acbm" {
		t.Fatalf("format = %q", img.Format)
	}
	gotRow0 := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	if gotRow0 != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("pixel(0,0) = %#v", gotRow0)
	}
	gotRow1 := color.RGBAModel.Convert(img.Image.At(0, 1)).(color.RGBA)
	if gotRow1 != (color.RGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("pixel(0,1) = %#v", gotRow1)
	}
}

func TestDecodeACBMMaskPlaneAlpha(t *testing.T) {
	body := []byte{
		0x80, 0x00, // plane 0 row 0
		0x80, 0x00, // plane 0 row 1
		0x80, 0x00, // mask row 0: opaque
		0x00, 0x00, // mask row 1: transparent
	}
	cmap := []byte{0, 0, 0, 255, 255, 255}
	data := makeIFFBitmapForTestWithMasking(t, "ACBM", 8, 2, 1, 1, 0, 0, 0, cmap, body)

	img, err := ACBMDecoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	gotOpaque := color.NRGBAModel.Convert(img.Image.At(0, 0)).(color.NRGBA)
	if gotOpaque != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("pixel(0,0) = %#v", gotOpaque)
	}
	gotTransparent := color.NRGBAModel.Convert(img.Image.At(0, 1)).(color.NRGBA)
	if gotTransparent.A != 0 {
		t.Fatalf("pixel(0,1) alpha = %d, want 0", gotTransparent.A)
	}
}

func TestDecodeILBMCRNGCreatesAnimationFrames(t *testing.T) {
	body := []byte{0x40, 0x00, 0x00, 0x00} // pixel 1 uses color 1
	cmap := []byte{
		0, 0, 0,
		255, 0, 0,
		0, 255, 0,
	}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 8, 1, 2, 0, 0, 0, 0, cmap, []testChunk{
		{id: "CRNG", payload: []byte{0, 0, 0x40, 0x00, 0, 1, 1, 2}},
	}, body)

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if len(img.Frames) != 2 {
		t.Fatalf("frame count = %d, want 2", len(img.Frames))
	}
	got0 := color.RGBAModel.Convert(img.Frames[0].Image.At(1, 0)).(color.RGBA)
	if got0 != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("frame 0 pixel = %#v", got0)
	}
	got1 := color.RGBAModel.Convert(img.Frames[1].Image.At(1, 0)).(color.RGBA)
	if got1 != (color.RGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("frame 1 pixel = %#v", got1)
	}
	if img.Meta["colorCycles"] == nil {
		t.Fatal("missing colorCycles metadata")
	}
}

type testChunk struct {
	id      string
	payload []byte
}

func makeILBMForTest(t *testing.T, w, h, planes int, camg uint32, cmap []byte, body []byte) []byte {
	return makeIFFBitmapForTest(t, "ILBM", w, h, planes, camg, 0, cmap, body)
}

func makeIFFBitmapForTest(t *testing.T, formType string, w, h, planes int, camg uint32, compression byte, cmap []byte, body []byte) []byte {
	return makeIFFBitmapForTestWithMasking(t, formType, w, h, planes, 0, 0, camg, compression, cmap, body)
}

func makeIFFBitmapForTestWithMasking(t *testing.T, formType string, w, h, planes int, masking byte, transparent uint16, camg uint32, compression byte, cmap []byte, body []byte) []byte {
	return makeIFFBitmapForTestWithChunks(t, formType, w, h, planes, masking, transparent, camg, compression, cmap, nil, body)
}

func makeIFFBitmapForTestWithChunks(t *testing.T, formType string, w, h, planes int, masking byte, transparent uint16, camg uint32, compression byte, cmap []byte, extra []testChunk, body []byte) []byte {
	t.Helper()
	var chunks bytes.Buffer
	writeChunk := func(id string, payload []byte) {
		chunks.WriteString(id)
		_ = binary.Write(&chunks, binary.BigEndian, uint32(len(payload)))
		chunks.Write(payload)
		if len(payload)%2 == 1 {
			chunks.WriteByte(0)
		}
	}

	bmhd := []byte{
		byte(w >> 8), byte(w),
		byte(h >> 8), byte(h),
		0, 0, 0, 0,
		byte(planes),
		masking,
		compression,
		0,
		byte(transparent >> 8), byte(transparent),
		10, 10,
		byte(w >> 8), byte(w), byte(h >> 8), byte(h),
	}
	writeChunk("BMHD", bmhd)
	if len(cmap) > 0 {
		writeChunk("CMAP", cmap)
	}
	if camg != 0 {
		camgBytes := []byte{byte(camg >> 24), byte(camg >> 16), byte(camg >> 8), byte(camg)}
		writeChunk("CAMG", camgBytes)
	}
	for _, chunk := range extra {
		writeChunk(chunk.id, chunk.payload)
	}
	bitmapChunkID := "BODY"
	if formType == "ACBM" {
		bitmapChunkID = "ABIT"
	}
	writeChunk(bitmapChunkID, body)

	var out bytes.Buffer
	out.WriteString("FORM")
	_ = binary.Write(&out, binary.BigEndian, uint32(4+chunks.Len()))
	out.WriteString(formType)
	out.Write(chunks.Bytes())
	return out.Bytes()
}

func setPixelValue(body []byte, rowBytes, planes, x, value int) {
	bit := byte(1 << uint(7-(x%8)))
	byteOffset := x / 8
	for plane := 0; plane < planes; plane++ {
		if value&(1<<uint(plane)) != 0 {
			body[plane*rowBytes+byteOffset] |= bit
		}
	}
}
