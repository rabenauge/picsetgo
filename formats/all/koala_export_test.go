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

func TestKoalaExportDiscoveryAndOptions(t *testing.T) {
	info, err := picsetgo.ExportFormat("koala")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(info.Extensions, []string{".koa", ".kla"}) || info.SupportsAnimation || info.SupportsTransparency || info.SupportsPartialAlpha {
		t.Fatalf("unexpected Koala export capabilities: %+v", info)
	}
	for _, ext := range []string{".koa", ".kla"} {
		got, err := picsetgo.ExportFormatByExtension(ext)
		if err != nil || got.Format != "koala" {
			t.Fatalf("extension %s: %+v, %v", ext, got, err)
		}
	}
	src := image.NewPaletted(image.Rect(0, 0, 160, 200), color.Palette{color.NRGBA{A: 255}})
	img := &picsetgo.Image{Image: src}
	baseline, err := picsetgo.EncodeBytes(img, "koala", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.EncodeBytes(img, "koala", &picsetgo.EncodeOptions{FormatOptions: (*picsetgo.C64EncodeOptions)(nil)})
	if err != nil || !bytes.Equal(got, baseline) {
		t.Fatalf("typed nil options changed defaults: %v", err)
	}
	for _, options := range []any{42, picsetgo.C64EncodeOptions{}, &picsetgo.PNGOptions{}} {
		var out bytes.Buffer
		err := picsetgo.Encode(&out, img, "koala", &picsetgo.EncodeOptions{FormatOptions: options})
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("invalid options %T: %v, wrote %d bytes", options, err, out.Len())
		}
	}
	img.Frames = []picsetgo.AnimationFrame{{Image: src, Delay: 10}}
	var out bytes.Buffer
	err = picsetgo.Encode(&out, img, "koala", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames})
	if !errors.Is(err, picsetgo.ErrAnimationNotSupported) || out.Len() != 0 {
		t.Fatalf("animation should be rejected before writing: %v", err)
	}
}
