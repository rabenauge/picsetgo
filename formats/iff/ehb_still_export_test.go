package iff

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEHBStillResave(t *testing.T) {
	// Duplicate base registers, distinct half-bright pixels, and an unused
	// register with full RGB8 precision cannot be recovered from visible RGB.
	cmap := make([]byte, 3*32)
	copy(cmap[3:], []byte{19, 37, 255, 19, 37, 255})
	copy(cmap[93:], []byte{7, 41, 133})
	for _, mask := range []byte{maskNone, maskHasMask, maskHasTransparent} {
		body := make([]byte, 12)
		for x, idx := range []int{2, 33, 34, 1, 63} {
			setPixelValue(body, 2, 6, x, idx)
		}
		if mask == maskHasMask {
			body = append(body, 0xa8, 0)
		}
		src := makeIFFBitmapForTestWithMasking(t, "ILBM", 5, 1, 6, mask, 34, 0x29084, 0, cmap, body)
		img, err := picsetgo.Decode(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, opts := range []*picsetgo.EncodeOptions{nil, {Animation: picsetgo.AnimationFirstFrame, FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}}} {
			out, err := picsetgo.EncodeBytes(img, "ilbm", opts)
			if err != nil {
				t.Fatalf("mask %d: %v", mask, err)
			}
			original, saved := exportChunks(t, src), exportChunks(t, out)
			header := bytes.Clone(original["BMHD"])
			if opts != nil {
				header[10] = 1
			}
			if !bytes.Equal(saved["CAMG"], original["CAMG"]) || !bytes.Equal(saved["BMHD"], header) || !bytes.Equal(saved["CMAP"], cmap) {
				t.Fatalf("mask %d: changed EHB mode, geometry or base registers", mask)
			}
			p, err := parse(out)
			if err != nil {
				t.Fatal(err)
			}
			raw, _, _, _, err := preparePlanarBody(p)
			if err != nil || !bytes.Equal(raw, body) {
				t.Fatalf("mask %d: saved indices or mask differ: %x, %v", mask, raw, err)
			}
		}
	}
}

func TestEHBResaveCMAP(t *testing.T) {
	for _, tc := range []struct {
		name string
		cmap []byte
	}{
		{"missing", nil}, {"empty", []byte{}}, {"short", []byte{1, 2, 3}},
		// Extras are sometimes stored as a second bank of 32 colors. They
		// are file data only; rendered colors come from the first bank.
		{"surplus", bytes.Repeat([]byte{31, 67, 15}, 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var chunks []testChunk
			if tc.cmap != nil {
				chunks = []testChunk{{"CMAP", tc.cmap}}
			}
			body := make([]byte, 12)
			setPixelValue(body, 2, 6, 0, 63)
			src := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 6, 0, 0, camgHalfBrite, 0, nil, chunks, body)
			img, err := picsetgo.Decode(src)
			if err != nil {
				t.Fatal(err)
			}
			clear(src)
			out, err := picsetgo.EncodeBytes(img, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			saved, ok := exportChunks(t, out)["CMAP"]
			if ok != (tc.cmap != nil) || !bytes.Equal(saved, tc.cmap) {
				t.Fatalf("saved CMAP %x, present=%v; want %x, present=%v", saved, ok, tc.cmap, tc.cmap != nil)
			}
			// An edit to an implicit base register must become explicit.
			pal := img.Image.(*image.Paletted).Palette
			pal[31], pal[63] = color.RGBA{R: 33, A: 255}, color.RGBA{R: 16, A: 255}
			out, err = picsetgo.EncodeBytes(img, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			saved = exportChunks(t, out)["CMAP"]
			if len(saved) < 96 || !bytes.Equal(saved[93:96], []byte{33, 0, 0}) || len(tc.cmap) > 96 && !bytes.Equal(saved[96:], tc.cmap[96:]) {
				t.Fatalf("edited EHB CMAP %x", saved)
			}
		})
	}
}

func TestEHBStillExplicitProfile(t *testing.T) {
	body := make([]byte, 12)
	setPixelValue(body, 2, 6, 0, 32)
	src := makeIFFBitmapForTest(t, "ILBM", 1, 1, 6, camgHalfBrite, 0, []byte{255, 0, 0}, body)
	img, err := picsetgo.Decode(src)
	if err != nil {
		t.Fatal(err)
	}
	out, err := picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Hardware: "aga"}})
	if err != nil {
		t.Fatal(err)
	}
	again, err := picsetgo.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if again.Meta["mode"] != "paletted" || again.At(0, 0) != img.At(0, 0) {
		t.Fatalf("explicit indexed profile: mode %v, pixel %v", again.Meta["mode"], again.At(0, 0))
	}
}
