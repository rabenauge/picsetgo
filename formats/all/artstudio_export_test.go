package all_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestArtStudioExportDiscoveryAndOptions(t *testing.T) {
	info, err := picsetgo.ExportFormat("artstudio")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(info.Extensions, []string{".art"}) || info.SupportsAnimation || info.SupportsTransparency || info.SupportsPartialAlpha {
		t.Fatalf("unexpected ArtStudio export capabilities: %+v", info)
	}
	for _, ext := range []string{".art"} {
		got, err := picsetgo.ExportFormatByExtension(ext)
		if err != nil || got.Format != "artstudio" {
			t.Fatalf("extension %s: %+v, %v", ext, got, err)
		}
	}
	src := image.NewPaletted(image.Rect(0, 0, 320, 200), color.Palette{color.NRGBA{A: 255}})
	img := &picsetgo.Image{Image: src}
	baseline, err := picsetgo.EncodeBytes(img, "artstudio", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.Decode(baseline)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "artstudio" || decoded.Bounds() != src.Bounds() || !bytes.Equal(decoded.Image.(*image.Paletted).Pix, src.Pix) {
		t.Fatal("Art Studio export did not roundtrip through the complete decoder registry")
	}
	got, err := picsetgo.EncodeBytes(img, "artstudio", &picsetgo.EncodeOptions{FormatOptions: (*picsetgo.C64EncodeOptions)(nil)})
	if err != nil || !bytes.Equal(got, baseline) {
		t.Fatalf("typed nil options changed defaults: %v", err)
	}
	background := uint8(0)
	for _, options := range []any{42, picsetgo.C64EncodeOptions{}, &picsetgo.PNGOptions{}, &picsetgo.C64EncodeOptions{Background: &background}} {
		var out bytes.Buffer
		err := picsetgo.Encode(&out, img, "artstudio", &picsetgo.EncodeOptions{FormatOptions: options})
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("invalid options %T: %v, wrote %d bytes", options, err, out.Len())
		}
	}
	img.Frames = []picsetgo.AnimationFrame{{Image: src, Delay: 10}}
	var out bytes.Buffer
	err = picsetgo.Encode(&out, img, "artstudio", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames})
	if !errors.Is(err, picsetgo.ErrAnimationNotSupported) || out.Len() != 0 {
		t.Fatalf("animation should be rejected before writing: %v", err)
	}
}
