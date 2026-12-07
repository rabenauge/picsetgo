package iff

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// Register 1 turns red above the image, then green on line 1. Line 2
// has no update and must keep the green register.
func scanlineFixture() []byte {
	return []byte{0, 0, 0, 1, 0xff, 0xff, 0, 4, 0, 2, 0, 1, 0, 1, 0, 1, 0, 0, 0, 2,
		0xa0, 0, 0, 0, 1, 0, 0x1f, 0, 1, 0, 0x10, 0xf0}
}

func TestPCHGScanlineRenderingAndSave(t *testing.T) {
	for _, tc := range []struct {
		name         string
		planes, code int
		camg         uint32
		level        byte
	}{
		{"indexed", 1, 1, 0, 255}, {"half-bright", 6, 33, camgHalfBrite, 127}, {"ham6", 6, 1, camgHAM, 255}, {"ham8", 8, 1, camgHAM, 255},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := make([]byte, 2*(tc.planes+1))
			setPixelValue(row, 2, tc.planes, 0, tc.code)
			setPixelValue(row, 2, tc.planes, 1, tc.code)
			row[2*tc.planes] = 0x80
			data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 3, tc.planes, 1, 0, tc.camg, 0, []byte{0, 0, 0, 0, 0, 255}, []testChunk{{"PCHG", scanlineFixture()}}, bytes.Repeat(row, 3))
			check := func(im image.Image) {
				t.Helper()
				for y := range 3 {
					want := color.NRGBA{G: tc.level, A: 255}
					if y == 0 {
						want = color.NRGBA{R: tc.level, A: 255}
					}
					if got := im.At(0, y); got != want {
						t.Fatalf("line %d: got %v want %v", y, got, want)
					}
					if _, _, _, a := im.At(1, y).RGBA(); a != 0 {
						t.Fatalf("line %d: lost mask", y)
					}
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.ColorModel != color.NRGBAModel {
				t.Fatalf("config: %v %v", cfg, err)
			}
			im, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			check(im)
			b, err := picsetgo.EncodeBytes(im, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(b, scanlineFixture()) {
				t.Fatal("PCHG was lost")
			}
			again, err := picsetgo.Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			check(again)
		})
	}
}

func TestANIMPCHGFrameUpdate(t *testing.T) {
	base := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 1, 0, 0, 0, 0, []byte{0, 0, 0, 0, 0, 255}, nil, []byte{0x80, 0})
	header := animTestHeader(1, 1)
	update := animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", animTestDelta()}, testChunk{"PCHG", scanlineFixture()})
	next := animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", animTestDelta()})
	im, err := (ANIMDecoder{}).Decode(animTestFile(base, update, next))
	if err != nil {
		t.Fatal(err)
	}
	for i, frame := range im.Frames {
		want := color.NRGBA{R: 255, A: 255}
		if i == 0 {
			want = color.NRGBA{B: 255, A: 255}
		}
		if got := color.NRGBAModel.Convert(frame.Image.At(0, 0)); got != want {
			t.Fatalf("frame %d: %v want %v", i, got, want)
		}
	}
}

func TestPCHGAlphaAndColorCycle(t *testing.T) {
	// The cycle swaps CMAP registers. PCHG overrides register 1 halfway
	// through each refresh with a partially opaque color.
	pchg := []byte{0, 0, 0, 6, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1, 0x80, 0, 0, 0, 0, 1, 0, 1, 128, 221, 51, 34}
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 2, 1, 0, 0, 0, 0, []byte{255, 0, 0, 0, 0, 255}, []testChunk{
		{"PCHG", pchg}, {"CRNG", []byte{0, 0, 0x40, 0, 0, 1, 0, 1}}, {"ANNO", []byte("test")},
	}, []byte{0x80, 0, 0x80, 0})
	im, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(im.Frames) != 2 {
		t.Fatalf("frames: %d", len(im.Frames))
	}
	wantAlpha := color.NRGBA{R: 221, G: 34, B: 51, A: 128}
	for i, frame := range im.Frames {
		top := color.NRGBA{B: 255, A: 255}
		if i == 1 {
			top = color.NRGBA{R: 255, A: 255}
		}
		if frame.Image.At(0, 0) != top || frame.Image.At(0, 1) != wantAlpha {
			t.Fatalf("frame %d: %v %v", i, frame.Image.At(0, 0), frame.Image.At(0, 1))
		}
	}
	for _, mode := range []picsetgo.AnimationMode{picsetgo.AnimationAuto, picsetgo.AnimationFirstFrame} {
		b, err := picsetgo.EncodeBytes(im, "ilbm", &picsetgo.EncodeOptions{Animation: mode})
		if err != nil {
			t.Fatal(err)
		}
		saved, err := picsetgo.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if saved.At(0, 1) != wantAlpha || saved.Meta["annotations"].([]string)[0] != "test" || (len(saved.Frames) > 0) != (mode == picsetgo.AnimationAuto) {
			t.Fatalf("export mode %d: %v", mode, saved)
		}
	}
	im.Image.(*image.NRGBA).SetNRGBA(0, 1, color.NRGBA{G: 255, A: 255})
	if _, err := picsetgo.EncodeBytes(im, "ilbm", nil); err == nil {
		t.Fatal("PCHG export discarded a pixel edit")
	}
}
