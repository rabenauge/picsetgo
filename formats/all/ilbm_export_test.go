package all_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestILBMExportDiscoveryAndOptions(t *testing.T) {
	info, err := picsetgo.ExportFormat("ilbm")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(info.Extensions, []string{".iff", ".ilbm", ".lbm"}) || info.SupportsAnimation || !info.SupportsTransparency || info.SupportsPartialAlpha {
		t.Fatalf("unexpected ILBM export capabilities: %+v", info)
	}
	for _, ext := range []string{".iff", ".ilbm", ".lbm"} {
		got, err := picsetgo.ExportFormatByExtension(ext)
		if err != nil || got.Format != "ilbm" {
			t.Fatalf("extension %s: %+v, %v", ext, got, err)
		}
	}
	src := image.NewPaletted(image.Rect(0, 0, 320, 200), color.Palette{color.NRGBA{A: 255}})
	img := &picsetgo.Image{Image: src}
	baseline, err := picsetgo.EncodeBytes(img, "ilbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.Decode(baseline)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "ilbm" || decoded.Bounds() != src.Bounds() || !bytes.Equal(decoded.Image.(*image.Paletted).Pix, src.Pix) {
		t.Fatal("ILBM export did not roundtrip through the complete decoder registry")
	}
	got, err := picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: (*picsetgo.ILBMEncodeOptions)(nil)})
	if err != nil || !bytes.Equal(got, baseline) {
		t.Fatalf("typed nil options changed defaults: %v", err)
	}
	for _, options := range []any{42, picsetgo.ILBMEncodeOptions{}, &picsetgo.PNGOptions{}, &picsetgo.C64EncodeOptions{}} {
		var out bytes.Buffer
		err := picsetgo.Encode(&out, img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: options})
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("invalid options %T: %v, wrote %d bytes", options, err, out.Len())
		}
	}
	img.Frames = []picsetgo.AnimationFrame{{Image: src, Delay: 10}}
	var out bytes.Buffer
	err = picsetgo.Encode(&out, img, "ilbm", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames})
	if !errors.Is(err, picsetgo.ErrAnimationNotSupported) || out.Len() != 0 {
		t.Fatalf("animation should be rejected before writing: %v", err)
	}
}

func TestILBMExportBundledImages(t *testing.T) {
	for _, fixture := range []struct{ name, hardware string }{
		{"ilbm_1plane_checker.iff", "ocs"},
		{"ilbm_5plane_32color_uncompressed.iff", "aga"},
		{"ilbm_5plane_32color_byterun1.iff", "aga"},
	} {
		for _, compression := range []string{"none", "byterun1"} {
			t.Run(fixture.name+"/"+compression, func(t *testing.T) {
				data, err := os.ReadFile("../../testimgs/iff/" + fixture.name)
				if err != nil {
					t.Fatal(err)
				}
				src, err := picsetgo.Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				// The 32-color fixtures use arbitrary 8-bit RGB values, requiring AGA.
				data, err = picsetgo.EncodeBytes(src, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{
					Hardware: fixture.hardware, Compression: compression,
				}})
				if err != nil {
					t.Fatal(err)
				}
				got, err := picsetgo.Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if got.Format != "ilbm" || got.Bounds() != src.Bounds() {
					t.Fatalf("unexpected decoded format/bounds: %s, %v", got.Format, got.Bounds())
				}
				for y := 0; y < src.Bounds().Dy(); y++ {
					for x := 0; x < src.Bounds().Dx(); x++ {
						if color.NRGBAModel.Convert(got.At(x, y)) != color.NRGBAModel.Convert(src.At(x, y)) {
							t.Fatalf("changed pixel at (%d,%d)", x, y)
						}
					}
				}
			})
		}
	}
}
