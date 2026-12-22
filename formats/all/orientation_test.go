package all_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/jpeg"
	"github.com/rabenauge/picsetgo/metadata/tiff"
	"github.com/rabenauge/picsetgo/metadata/webp"
)

func TestOrientationExports(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var exif metadata.Registry
	for _, a := range []metadata.CapabilityProvider{jpeg.Adapter{NewFieldStandard: "EXIF"}, webp.Adapter{NewFieldStandard: "EXIF"}, tiff.Adapter{NewFieldStandard: "TIFF"}} {
		if err := exif.Register(a); err != nil {
			t.Fatal(err)
		}
	}
	src := image.NewNRGBA64(image.Rect(0, 0, 3, 2))
	src.SetNRGBA64(0, 1, color.NRGBA64{R: 0xabcd, A: 0x4321})
	for _, format := range []string{"jpeg", "tiff", "webp"} {
		t.Run(format, func(t *testing.T) {
			b, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			var tagged bytes.Buffer
			if err := exif.Update(t.Context(), format, bytes.NewReader(b), &tagged, metadata.Patch{{Field: metadata.Orientation, Op: metadata.Set, Values: []string{"6"}}}); err != nil {
				t.Fatal(err)
			}
			stored, err := picsetgo.Decode(tagged.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			display := stored.AutoOrient(tagged.Bytes())
			if display.Bounds().Size() != image.Pt(2, 3) || display.At(0, 0) != stored.At(0, 1) {
				t.Fatalf("orientation lost in %s", format)
			}
			out, err := picsetgo.EncodePNG(display)
			if err != nil {
				t.Fatal(err)
			}
			m, err := r.Read(t.Context(), "png", bytes.NewReader(out))
			if err != nil || len(m.Fields[metadata.Orientation]) > 0 {
				t.Fatal("stale orientation", err)
			}
			back, err := picsetgo.Decode(out)
			if err != nil || back.Bounds() != display.Bounds() {
				t.Fatal("export dimensions", err)
			}
			if format == "tiff" && color.NRGBA64Model.Convert(back.At(0, 0)) != src.At(0, 1) {
				t.Fatalf("lost precision: %v", back.At(0, 0))
			}
		})
	}
}

func TestPNGOrientations(t *testing.T) {
	for i, indices := range [][6]byte{
		{0, 1, 2, 3, 4, 5}, {2, 1, 0, 5, 4, 3}, {5, 4, 3, 2, 1, 0}, {3, 4, 5, 0, 1, 2},
		{0, 3, 1, 4, 2, 5}, {3, 0, 4, 1, 5, 2}, {5, 2, 4, 1, 3, 0}, {2, 5, 1, 4, 0, 3},
		{0, 1, 2, 3, 4, 5}, // invalid value 9
	} {
		data := testfixture.OrientedPNG(t, byte(i+1))
		got, err := picsetgo.DecodePreviewBytes(t.Context(), data, picsetgo.PreviewOptions{AutoOrient: true, FullSize: true})
		if err != nil {
			t.Fatal(err)
		}
		w := 3
		if i >= 4 && i < 8 {
			w = 2
		}
		if got.Bounds().Dx() != w {
			t.Fatal(i, got.Bounds())
		}
		for j, k := range indices {
			if got.At(j%w, j/w) != (color.Gray{Y: k}) {
				t.Fatal(i, j, k)
			}
		}
	}
}
