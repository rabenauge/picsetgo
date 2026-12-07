package zxspectrum

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func checkSpectrumPixels(t *testing.T, img image.Image, wantAt func(int, int) color.NRGBA) {
	t.Helper()
	if img.Bounds() != image.Rect(0, 0, 256, 192) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for y := 0; y < 192; y++ {
		for x := 0; x < 256; x++ {
			if got, want := color.NRGBAModel.Convert(img.At(x, y)), wantAt(x, y); got != want {
				t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

func TestSCRLiteralScreenAddressesThroughPNG(t *testing.T) {
	data := make([]byte, 6912)
	for i := 6144; i < len(data); i++ {
		data[i] = 7 // normal white ink, black paper
	}
	// Literal byte addresses at scanline, character-row and third boundaries.
	// Do not construct fixtures with the decoder's bitmapOffset helper.
	for offset, b := range map[int]byte{
		0x0000: 0x80, 0x001f: 0x01, 0x0100: 0x40, 0x0700: 0x20,
		0x0020: 0x10, 0x07e0: 0x08, 0x0800: 0x04, 0x0fe0: 0x02,
		0x1000: 0x01, 0x17ff: 0x01,
	} {
		data[offset] = b
	}
	lit := map[image.Point]bool{
		{0, 0}: true, {255, 0}: true, {1, 1}: true, {2, 7}: true,
		{3, 8}: true, {4, 63}: true, {5, 64}: true, {6, 127}: true,
		{7, 128}: true, {255, 191}: true,
	}
	wantAt := func(x, y int) color.NRGBA {
		if lit[image.Pt(x, y)] {
			return color.NRGBA{215, 215, 215, 255}
		}
		return color.NRGBA{A: 255}
	}
	original := bytes.Clone(data)
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "zxspectrum-scr" || decoded.Meta["hasFlash"] != false || len(decoded.Frames) != 0 {
		t.Fatalf("unexpected static image: format=%q meta=%v frames=%d", decoded.Format, decoded.Meta, len(decoded.Frames))
	}
	checkSpectrumPixels(t, decoded.Image, wantAt)
	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	checkSpectrumPixels(t, exported, wantAt)
	if !bytes.Equal(data, original) {
		t.Fatal("input changed")
	}
}

func TestSCRAllInkPaperColorsAndAttributeCells(t *testing.T) {
	palette := []color.NRGBA{
		{0, 0, 0, 255}, {0, 0, 215, 255}, {215, 0, 0, 255}, {215, 0, 215, 255},
		{0, 215, 0, 255}, {0, 215, 215, 255}, {215, 215, 0, 255}, {215, 215, 215, 255},
		{0, 0, 0, 255}, {0, 0, 255, 255}, {255, 0, 0, 255}, {255, 0, 255, 255},
		{0, 255, 0, 255}, {0, 255, 255, 255}, {255, 255, 0, 255}, {255, 255, 255, 255},
	}
	data := make([]byte, 6912)
	for cell := 0; cell < 16; cell++ {
		data[cell] = 0xaa // alternating ink/paper on only the first scanline
		data[6144+cell] = byte(cell%8) | byte(7-cell%8)<<3
		if cell >= 8 {
			data[6144+cell] |= 0x40
		}
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	checkSpectrumPixels(t, decoded.Image, func(x, y int) color.NRGBA {
		if y >= 8 || x >= 128 {
			return palette[0]
		}
		cell := x / 8
		if y == 0 && x%2 == 0 {
			return palette[cell]
		}
		if cell < 8 {
			return palette[7-cell]
		}
		return palette[23-cell]
	})
}

func TestSCRLastAttributeFlashThroughGIF(t *testing.T) {
	data := make([]byte, 6912)
	data[0] = 0x80
	data[6144] = 0x4a // stable bright red ink / blue paper
	data[6143] = 0x01
	data[6911] = 0xca // flashing bright red ink / blue paper at bottom right
	original := bytes.Clone(data)
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Meta["hasFlash"] != true || len(decoded.Frames) != 2 {
		t.Fatalf("meta=%v frames=%d", decoded.Meta, len(decoded.Frames))
	}
	encoded, err := picsetgo.EncodeGIF(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := gif.DecodeAll(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if len(exported.Image) != 2 || len(exported.Delay) != 2 {
		t.Fatalf("GIF frames=%d delays=%v", len(exported.Image), exported.Delay)
	}
	for frame := 0; frame < 2; frame++ {
		if decoded.Frames[frame].Delay != 32 || exported.Delay[frame] != 32 {
			t.Fatalf("frame %d delay: decoded=%d exported=%d", frame, decoded.Frames[frame].Delay, exported.Delay[frame])
		}
		wantAt := func(x, y int) color.NRGBA {
			if x < 8 && y < 8 {
				if x == 0 && y == 0 {
					return color.NRGBA{R: 255, A: 255}
				}
				return color.NRGBA{B: 255, A: 255}
			}
			if x >= 248 && y >= 184 {
				ink := x == 255 && y == 191
				if ink != (frame == 1) {
					return color.NRGBA{R: 255, A: 255}
				}
				return color.NRGBA{B: 255, A: 255}
			}
			return color.NRGBA{A: 255}
		}
		checkSpectrumPixels(t, decoded.Frames[frame].Image, wantAt)
		checkSpectrumPixels(t, exported.Image[frame], wantAt)
		if frame == 0 {
			checkSpectrumPixels(t, decoded.Image, wantAt)
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("input changed")
	}
}

func TestSCRRejectsIncompleteAndOverlongFiles(t *testing.T) {
	for _, size := range []int{0, 1, 6144, 6911, 6913, 13824} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := make([]byte, size)
			if (Decoder{}).Match(data) {
				t.Fatal("Match accepted wrong size")
			}
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}
