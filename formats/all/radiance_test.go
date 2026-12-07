package all_test

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestRadianceHDRExportsNativeSamplesToOpenEXR(t *testing.T) {
	data := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\nPRIMARIES=.64 .33 .30 .60 .15 .06 .3127 .3290\n\n-Y 1 +X 1\n"),
		128, 64, 32, 131)
	src, err := picsetgo.DecodeReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if src.Format != "radiance" {
		t.Fatalf("decoded format = %q", src.Format)
	}
	exr, err := picsetgo.EncodeBytes(src, "openexr", nil)
	if err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.Decode(exr)
	if err != nil {
		t.Fatal(err)
	}
	native, ok := img.Image.(interface {
		RGBAFloat32At(x, y int) (float32, float32, float32, float32)
	})
	if !ok {
		t.Fatalf("OpenEXR image has type %T", img.Image)
	}
	r, g, b, a := native.RGBAFloat32At(0, 0)
	if r != 4.015625 || g != 2.015625 || b != 1.015625 || a != 1 {
		t.Fatalf("native samples = (%g, %g, %g, %g)", r, g, b, a)
	}

	for _, tc := range []struct{ format, extension string }{{"radiance", ".hdr"}, {"xyze", ".xyze"}} {
		t.Run(tc.format, func(t *testing.T) {
			info, err := picsetgo.ExportFormatByExtension(tc.extension)
			if err != nil || info.Format != tc.format || info.SupportsTransparency {
				t.Fatalf("export info = %+v, %v", info, err)
			}
			encoded, err := picsetgo.EncodeBytes(img, tc.format, nil)
			if err != nil {
				t.Fatal(err)
			}
			result, err := picsetgo.Decode(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if result.Bounds() != image.Rect(0, 0, 1, 1) {
				t.Fatalf("unexpected output dimensions: %v", result.Bounds())
			}
			r, _, _, _ := result.Image.(interface {
				RGBAFloat32At(x, y int) (float32, float32, float32, float32)
			}).RGBAFloat32At(0, 0)
			if math.Abs(float64(r)-4.015625) > 0.05 {
				t.Errorf("red HDR sample = %g", r)
			}
		})
	}
}
