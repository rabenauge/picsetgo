package iff

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestSaveHAMGradientStill(t *testing.T) {
	for _, filename := range []string{"ilbm_ham6_gradient.iff", "ilbm_ham8_aga_gradient.iff"} {
		t.Run(filename, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/iff/" + filename)
			if err != nil {
				t.Fatal(err)
			}
			source, err := parse(data)
			if err != nil {
				t.Fatal(err)
			}
			wantBody, _, _, _, err := preparePlanarBody(source)
			if err != nil {
				t.Fatal(err)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, opt := range []*picsetgo.EncodeOptions{nil, {Animation: picsetgo.AnimationFirstFrame, FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}}} {
				out, err := picsetgo.EncodeBytes(img, "ilbm", opt)
				if err != nil {
					t.Fatal(err)
				}
				saved, err := parse(out)
				if err != nil {
					t.Fatal(err)
				}
				gotBody, _, _, _, err := preparePlanarBody(saved)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(wantBody, gotBody) || saved.camg != source.camg || saved.head.NPlanes != source.head.NPlanes || !bytes.Equal(exportChunks(t, out)["CMAP"], exportChunks(t, data)["CMAP"]) {
					t.Fatal("source HAM commands, display mode or registers changed")
				}
			}
		})
	}
}

func TestSaveHAMStillAsIndexed(t *testing.T) {
	cmap := []byte{0, 0, 0, 255, 0, 0}
	body := make([]byte, 12)
	setPixelValue(body, 2, 6, 0, 1)
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 6, 0, 0, camgHAM, 0, cmap, nil, body)
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	opt := &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Hardware: "aga"}}
	out, err := picsetgo.EncodeBytes(img, "ilbm", opt)
	if err != nil {
		t.Fatal(err)
	}
	again, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if again.Meta["mode"] != "paletted" || again.At(0, 0) != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("unexpected indexed conversion: %v %v", again.Meta, again.At(0, 0))
	}
}

func TestSaveHAMRejectsUnrepresentableEditInSourceMode(t *testing.T) {
	body := make([]byte, 2*6)
	data := makeIFFBitmapForTest(t, "ILBM", 1, 1, 6, camgHAM, 0, []byte{0, 0, 0}, body)
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := color.RGBA{R: 5, G: 3, B: 2, A: 255}
	img.Image.(*image.RGBA).SetRGBA(0, 0, want)
	out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
	if err == nil || !strings.Contains(err.Error(), "source HAM mode and palette") || out != nil {
		t.Fatalf("expected native representability error, got %d bytes and %v", len(out), err)
	}
	out, err = picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Planes: 24}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["mode"] != "truecolor-24" || color.RGBAModel.Convert(got.At(0, 0)) != want {
		t.Fatalf("unexpected 24-bit conversion: %v %v", got.Meta, got.At(0, 0))
	}
}

func TestSaveEditedHAMGradientInSourceMode(t *testing.T) {
	for _, filename := range []string{"ilbm_ham6_gradient.iff", "ilbm_ham8_aga_gradient.iff"} {
		t.Run(filename, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/iff/" + filename)
			if err != nil {
				t.Fatal(err)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			rect := img.Bounds()
			// The opening pixel selects a base register. The last pixel can
			// reuse that register without affecting its neighbors.
			got := img.Image.(*image.RGBA)
			got.Set(rect.Max.X-1, rect.Max.Y-1, got.At(0, rect.Max.Y-1))
			saved, err := picsetgo.EncodeBytes(img, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			original, exported := exportChunks(t, data), exportChunks(t, saved)
			if !bytes.Equal(original["CAMG"], exported["CAMG"]) || !bytes.Equal(original["CMAP"], exported["CMAP"]) || original["BMHD"][8] != exported["BMHD"][8] {
				t.Fatal("edit changed display mode, base palette or bitplanes")
			}
			after, err := picsetgo.Decode(saved)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, after.Image.(*image.RGBA).Pix) {
				t.Fatal("edit or neighboring pixels changed during export")
			}
		})
	}
}

func TestSaveEditedHAMUsesTransparentPixelForChannelChange(t *testing.T) {
	cmap := make([]byte, 16*3)
	body := make([]byte, 2*7)
	body[12] = 0x40 // Only the second pixel is visible.
	data := makeIFFBitmapForTestWithMasking(t, "ILBM", 2, 1, 6, maskHasMask, 0, camgHAM, 0, cmap, body)
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	want := color.NRGBA{R: 255, B: 255, A: 255}
	img.Image.(*image.NRGBA).SetNRGBA(1, 0, want)
	out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["mode"] != "ham" || got.At(1, 0) != want || got.At(0, 0).(color.NRGBA).A != 0 {
		t.Fatalf("mask, HAM mode or visible pixel changed: %v", got.Meta)
	}
}
