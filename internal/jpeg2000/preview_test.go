package jpeg2000

import (
	"bytes"
	"image"
	"testing"

	codec "github.com/mrjoshuak/go-jpeg2000"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func TestPreviewResolution(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 256, 128))
	for y := range 128 {
		for x := range 256 {
			src.Pix[y*256+x] = byte(x/2 + y)
		}
	}
	var buf bytes.Buffer
	if err := codec.Encode(&buf, src, &codec.Options{Format: codec.FormatJ2K, NumResolutions: 5, Lossless: true}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	h, err := Inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ box, want image.Point }{
		{image.Pt(32, 32), image.Pt(64, 32)},
		{image.Pt(32, 8), image.Pt(32, 16)},
		{image.Pt(100, 100), src.Rect.Size()},
		{image.Point{}, src.Rect.Size()},
	} {
		img, err := h.DecodePreview(data, tc.box, checkWorkspace)
		if err != nil || img.Bounds().Size() != tc.want {
			t.Fatalf("box %v: got %v, %v", tc.box, img, err)
		}
		step := 256 / tc.want.X
		for y := range tc.want.Y {
			for x := range tc.want.X {
				v := img.(*image.Gray).GrayAt(x, y).Y
				expected := src.GrayAt(step*x, step*y).Y
				if diff := int(v) - int(expected); diff < -4 || diff > 4 {
					t.Fatalf("step %d pixel (%d,%d) = %d, want near %d", step, x, y, v, expected)
				}
			}
		}
	}
}

func TestPreviewPreservesAlphaSamples(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 256, 128))
	for i := range src.Pix {
		src.Pix[i] = byte(i*11 + i/4)
	}
	var buf bytes.Buffer
	if err := codec.Encode(&buf, src, &codec.Options{Format: codec.FormatJP2, NumResolutions: 5, Lossless: true}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	h, err := Inspect(data)
	if err != nil || h.Components != 4 {
		t.Fatalf("header %+v: %v", h, err)
	}
	img, err := h.DecodePreview(data, image.Pt(32, 16), checkWorkspace)
	if err != nil || img.Bounds() != src.Bounds() || !bytes.Equal(img.(*image.NRGBA).Pix, src.Pix) {
		t.Fatalf("unexpected alpha preview %T: %v", img, err)
	}
}

func checkWorkspace(w, h, bpp int) error { _, err := imagelimit.Bytes(w, h, bpp); return err }

func TestReducedPreviewGuardsFullRetry(t *testing.T) {
	// Force the reduced codec call to fail on missing data. The retry must
	// ask for the original workspace before entering the full codec.
	h := Header{Width: 256, Height: 128, Components: 3, BitDepth: 8, resolutions: 5, standard: true}
	var calls []image.Point
	_, err := h.DecodePreview(nil, image.Pt(32, 32), func(w, height, bpp int) error {
		calls = append(calls, image.Pt(w, height))
		if bpp != 48 {
			t.Fatalf("component budget = %d", bpp)
		}
		if w > 64 {
			return ErrWorkspace
		}
		return nil
	})
	if err != ErrWorkspace || len(calls) != 2 || calls[0] != image.Pt(64, 32) || calls[1] != image.Pt(256, 128) {
		t.Fatalf("checks %v, error %v", calls, err)
	}
}
