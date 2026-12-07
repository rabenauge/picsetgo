package radiance_test

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/radiance"
)

const rgbFormat = "FORMAT=32-bit_rle_rgbe\n"
const srgbPrimaries = "PRIMARIES=.64 .33 .30 .60 .15 .06 .3127 .3290\n"

func TestDecodeAllOrientations(t *testing.T) {
	for _, tc := range []struct {
		orientation string
		source      [6]byte
	}{
		{"-Y 2 +X 3", [6]byte{128, 129, 130, 131, 132, 133}},
		{"-Y 2 -X 3", [6]byte{130, 129, 128, 133, 132, 131}},
		{"+Y 2 +X 3", [6]byte{131, 132, 133, 128, 129, 130}},
		{"+Y 2 -X 3", [6]byte{133, 132, 131, 130, 129, 128}},
		{"+X 3 -Y 2", [6]byte{128, 131, 129, 132, 130, 133}},
		{"+X 3 +Y 2", [6]byte{131, 128, 132, 129, 133, 130}},
		{"-X 3 -Y 2", [6]byte{130, 133, 129, 132, 128, 131}},
		{"-X 3 +Y 2", [6]byte{133, 130, 132, 129, 131, 128}},
	} {
		t.Run(tc.orientation, func(t *testing.T) {
			var raster []byte
			for _, r := range tc.source {
				raster = append(raster, r, 64, 32, 136)
			}
			file := picture(rgbFormat, tc.orientation, raster)
			decoded, err := radiance.Decode(iotest.OneByteReader(bytes.NewReader(file)))
			if err != nil {
				t.Fatal(err)
			}
			img := decoded.(*picsetgo.Image).Image.(*radiance.HDRImage)
			if img.Bounds() != image.Rect(0, 0, 3, 2) {
				t.Fatalf("bounds = %v", img.Bounds())
			}
			for i := range 6 {
				r, g, b := img.NativeAt(i%3, i/3)
				if r != 128.5+float64(i) || g != 64.5 || b != 32.5 {
					t.Errorf("pixel %d = (%g, %g, %g)", i, r, g, b)
				}
			}
		})
	}
}

func TestDecodeOldRLEMultiByteRepeat(t *testing.T) {
	data := picture(rgbFormat, "-Y 1 +X 260", []byte{128, 64, 32, 136, 1, 1, 1, 2, 1, 1, 1, 1, 250, 64, 32, 136})
	img := decode(t, data)
	if got := img.Meta["compression"]; got != "old-rle" {
		t.Fatalf("compression = %v", got)
	}
	native := img.Image.(*radiance.HDRImage)
	for x := range 260 {
		want := 128.5
		if x == 259 {
			want = 250.5
		}
		if got, _, _ := native.NativeAt(x, 0); got != want {
			t.Fatalf("red sample %d = %g, want %g", x, got, want)
		}
	}
}

func TestDecodeComponentRLEWithTransposedScanlineLength(t *testing.T) {
	// The scanline length is the height here. It mixes a red literal packet
	// with short and full-length runs in the other channels.
	line := []byte{2, 2, 0, 8, 8, 128, 129, 130, 131, 132, 133, 134, 135,
		132, 64, 132, 65, 136, 32, 136, 136}
	img := decode(t, picture(rgbFormat, "+X 2 +Y 8", append(bytes.Clone(line), line...)))
	if img.Bounds() != image.Rect(0, 0, 2, 8) || img.Meta["compression"] != "rle" {
		t.Fatalf("decoded %v with metadata %v", img.Bounds(), img.Meta)
	}
	native := img.Image.(*radiance.HDRImage)
	for y := range 8 {
		r, g, b := native.NativeAt(1, y)
		wantG := 65.5
		if y >= 4 {
			wantG = 64.5
		}
		if r != 135.5-float64(y) || g != wantG || b != 32.5 {
			t.Errorf("pixel y=%d = (%g, %g, %g)", y, r, g, b)
		}
	}
}

func TestHeaderCorrectionsAndNativeReexport(t *testing.T) {
	data := picture(rgbFormat+srgbPrimaries+"EXPOSURE=2\nEXPOSURE=3\nCOLORCORR=2 1 .5\nCOLORCORR=1 3 2\nPIXASPECT=1.5\n",
		"-Y 1 +X 1", []byte{128, 64, 32, 136})
	img := decode(t, data)
	native := img.Image.(*radiance.HDRImage)
	r, g, b, a := native.RGBAFloat32At(0, 0)
	if r != float32(128.5/12) || g != float32(64.5/18) || b != float32(32.5/6) || a != 1 {
		t.Fatalf("corrected samples = (%g, %g, %g, %g)", r, g, b, a)
	}
	var out bytes.Buffer
	if err := radiance.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	head, raster, found := bytes.Cut(out.Bytes(), []byte("\n\n-Y 1 +X 1\n"))
	if !found || !bytes.Equal(raster, []byte{128, 64, 32, 136}) {
		t.Fatalf("1x1 output is not flat original RGBE: %x", raster)
	}
	for _, entry := range []string{"EXPOSURE=6", "COLORCORR=2 3 1", "PRIMARIES=0.64 0.33 0.3 0.6 0.15 0.06 0.3127 0.329", "PIXASPECT=1.5"} {
		if !strings.Contains(string(head), entry) {
			t.Errorf("missing %q in %q", entry, head)
		}
	}
}

func TestDecodeImageMagickUnspecifiedPrimaries(t *testing.T) {
	data := picture("GAMMA=1\nPRIMARIES=0 0 0 0 0 0 0 0\n"+rgbFormat,
		"-Y 1 +X 1", []byte{128, 128, 128, 131})
	img := decode(t, data).Image.(*radiance.HDRImage)
	r, g, b, a := img.RGBAFloat32At(0, 0)
	if r != 4.015625 || g != r || b != r || a != 1 {
		t.Fatalf("linear samples = (%g, %g, %g, %g)", r, g, b, a)
	}
}

func TestEncodeComponentRLEUsesNativePixels(t *testing.T) {
	var samples []byte
	for i := range 140 {
		samples = append(samples, 128+byte(i%64), 64, 32, 136)
	}
	src := decode(t, picture(rgbFormat, "-Y 1 +X 140", samples))
	encoded, err := picsetgo.EncodeBytes(src, "radiance", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, raster, _ := bytes.Cut(encoded, []byte("\n\n-Y 1 +X 140\n"))
	if !bytes.HasPrefix(raster, []byte{2, 2, 0, 140, 128}) || len(raster) >= len(samples) {
		t.Fatalf("expected compressed components with a 128-sample literal, start=%x", raster[:min(len(raster), 8)])
	}
	got := decode(t, encoded).Image.(*radiance.HDRImage)
	for i := range 140 {
		if r, g, b := got.NativeAt(i, 0); r != float64(samples[i*4])+.5 || g != 64.5 || b != 32.5 {
			t.Fatalf("pixel %d was changed by native re-export", i)
		}
	}
}

func TestXYZEPhotometricWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(5, 7, 6, 8))
	img.SetNRGBA(5, 7, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	encoded, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "xyze", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, raster, _ := bytes.Cut(encoded, []byte("\n\n-Y 1 +X 1\n"))
	want := []byte{179, 179, 179, 136}
	if len(raster) != 4 || raster[3] != want[3] {
		t.Fatalf("invalid XYZE raster = %x", raster)
	}
	for i := range 3 {
		if math.Abs(float64(raster[i])-float64(want[i])) > 1 {
			t.Fatalf("expected CIE equal-energy white scaled by 179, raster = %x", raster)
		}
	}
	decoded := decode(t, encoded)
	r, g, b, a := decoded.Image.(*radiance.HDRImage).RGBAFloat32At(0, 0)
	for _, v := range []float32{r, g, b, a} {
		// Quantization in XYZ is amplified by the inverse color matrix.
		if math.Abs(float64(v)-1) > .02 {
			t.Fatalf("scene-linear white = (%g, %g, %g, %g)", r, g, b, a)
		}
	}
	if decoded.Meta["encoding"] != "xyze" {
		t.Fatalf("metadata = %v", decoded.Meta)
	}
}

func TestRadianceExportCompositesAlphaInLinearLight(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	var out bytes.Buffer
	if err := radiance.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	r, _, _, a := decode(t, out.Bytes()).Image.(*radiance.HDRImage).RGBAFloat32At(0, 0)
	if r < .49 || r > .51 || a != 1 {
		t.Fatalf("red = %g, alpha = %g", r, a)
	}
}

func TestRejectsInvalidRadiance(t *testing.T) {
	for _, tc := range []struct {
		name string
		file []byte
	}{
		{"truncated header", []byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n")},
		{"repeated axis", picture(rgbFormat, "+X 2 -X 3", nil)},
		{"large dimensions", picture(rgbFormat, "-Y 10000 +X 10001", nil)},
		{"nonfinite metadata", picture(rgbFormat+"EXPOSURE=Inf\n", "-Y 1 +X 1", nil)},
		{"truncated flat data", picture(rgbFormat, "-Y 1 +X 2", []byte{128, 64, 32, 136})},
		{"old run has no previous pixel", picture(rgbFormat, "-Y 1 +X 7", []byte{1, 1, 1, 7})},
		{"old run crosses scanline", picture(rgbFormat, "-Y 1 +X 2", []byte{128, 64, 32, 136, 1, 1, 1, 2})},
		{"component width mismatch", picture(rgbFormat, "-Y 1 +X 8", []byte{2, 2, 0, 9})},
		{"zero component run", picture(rgbFormat, "-Y 1 +X 8", []byte{2, 2, 0, 8, 0, 0})},
		{"component run crosses scanline", picture(rgbFormat, "-Y 1 +X 8", []byte{2, 2, 0, 8, 137, 128})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if img, err := (radiance.Decoder{}).Decode(tc.file); img != nil || err == nil {
				t.Fatalf("Decode = %v, %v", img, err)
			}
		})
	}
	if (radiance.Decoder{}).MatchSignature([]byte("#?RADIANCE\nFORMAT=Radiance_octree\n\n")) {
		t.Error("Radiance octree claimed as an image")
	}
}

func picture(header, resolution string, raster []byte) []byte {
	return append([]byte("#?RADIANCE\n"+header+"\n"+resolution+"\n"), raster...)
}

func decode(t *testing.T, data []byte) *picsetgo.Image {
	t.Helper()
	img, err := (radiance.Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return img
}
