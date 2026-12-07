package openexr_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/formats/ktx2"
	"github.com/rabenauge/picsetgo/formats/openexr"
)

func TestExportOpenEXRRegisterByExtension(t *testing.T) {
	info, err := picsetgo.ExportFormatByExtension(".exr")
	if err != nil {
		t.Fatal(err)
	}
	if info.Format != "openexr" || info.MaxBitDepth != 32 || !info.SupportsTransparency || !info.SupportsPartialAlpha || info.SupportsAnimation {
		t.Fatalf("unexpected OpenEXR capabilities: %+v", info)
	}
}

func TestExportOpenEXRNativeSamples(t *testing.T) {
	channels := []rawChannel{
		{"R", 2, []uint32{0x47c35001, 0x80000000}},
		{"G", 2, []uint32{0xbf800000, 0x7f800000}},
		{"B", 2, []uint32{0xff800000, 0x7f800001}},
		{"A", 2, []uint32{0, 0x7fc01234}},
	}
	data, _ := rawEXR(channels, -7, 12)
	source, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	source.Meta["displayWindow"] = []int32{-8, 10, 5, 16}
	decoded := exportOpenEXR(t, source)
	got := decoded.Image.(*openexr.FloatImage)
	if got.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds = %v", got.Bounds())
	}
	for i, plane := range [][]float32{got.R, got.G, got.B, got.A} {
		for j, bits := range channels[i].values {
			if v := math.Float32bits(plane[j]); v != bits {
				t.Errorf("%s[%d] = %#08x, want %#08x", channels[i].name, j, v, bits)
			}
		}
	}
	for key, want := range map[string][]int32{"dataWindow": {-7, 12, -6, 12}, "displayWindow": {-8, 10, 5, 16}} {
		if got := decoded.Meta[key].([]int32); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
}

func TestExportOpenEXRLuminanceWithoutAlpha(t *testing.T) {
	data, _ := rawEXR([]rawChannel{{"beauty.Y", 2, []uint32{0x40800000, 0xc0000000}}}, 0, 0)
	source, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	decoded := exportOpenEXR(t, source)
	got := decoded.Image.(*openexr.FloatImage)
	if got.A != nil || &got.R[0] != &got.G[0] || &got.R[0] != &got.B[0] || !slices.Equal(got.R, []float32{4, -2}) {
		t.Fatalf("luminance planes were changed: R=%v G=%v B=%v A=%v", got.R, got.G, got.B, got.A)
	}
	if channels := decoded.Meta["channels"].(map[string]string); len(channels) != 1 || channels["Y"] != "float" {
		t.Fatalf("output channels = %v, want a single FLOAT Y channel", channels)
	}
}

func TestExportOpenEXRScanlineChunks(t *testing.T) {
	source, err := picsetgo.Decode(fixture(t, "grad_float_piz"))
	if err != nil {
		t.Fatal(err)
	}
	decoded := exportOpenEXR(t, source)
	if decoded.Bounds() != source.Bounds() || decoded.Meta["compression"] != "zip" {
		t.Fatalf("output bounds = %v, compression = %v", decoded.Bounds(), decoded.Meta["compression"])
	}
	want, got := source.Image.(*openexr.FloatImage), decoded.Image.(*openexr.FloatImage)
	if !slices.Equal(got.R, want.R) || !slices.Equal(got.G, want.G) || !slices.Equal(got.B, want.B) || !slices.Equal(got.A, want.A) {
		t.Fatal("FLOAT samples changed across compressed scanline chunks")
	}
}

func TestExportOpenEXRConvertsSRGBToPremultipliedLinear(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    color.Color
		want [4]float32
	}{
		{"8-bit straight alpha", color.NRGBA{R: 128, G: 5, B: 255, A: 128}, [4]float32{0.108353503, 0.00076179323, 0.501960814, 0.501960814}},
		{"16-bit straight alpha", color.NRGBA64{R: 128, G: 32768, B: 0x4321, A: 32768}, [4]float32{0.000075587639, 0.107025735, 0.0279548224, 0.500007629}},
		{"16-bit associated alpha", color.RGBA64{R: 0x4000, G: 0x2012, B: 0x0011, A: 0x8000}, [4]float32{0.107022204, 0.025548529, 0.000020077661, 0.500007629}},
		{"zero alpha", color.NRGBA64{R: 0xffff, G: 0x4321}, [4]float32{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := boundedEXRImage{Uniform: image.NewUniform(tc.c), rect: image.Rect(7, -2, 8, -1)}
			decoded := exportOpenEXR(t, &picsetgo.Image{Image: img})
			got := decoded.Image.(*openexr.FloatImage)
			if got.Bounds() != image.Rect(0, 0, 1, 1) {
				t.Fatalf("bounds = %v", got.Bounds())
			}
			r, g, b, a := got.RGBAFloat32At(0, 0)
			for i, v := range [4]float32{r, g, b, a} {
				if math.Abs(float64(v-tc.want[i])) > 1e-8 {
					t.Errorf("channel %d = %v, want %v", i, v, tc.want[i])
				}
			}
		})
	}
}

type boundedEXRImage struct {
	*image.Uniform
	rect image.Rectangle
}

func (i boundedEXRImage) Bounds() image.Rectangle { return i.rect }

func TestExportOpenEXRRejectsInvalidInputBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		name string
		img  image.Image
		opts *picsetgo.EncodeOptions
	}{
		{"empty image", &openexr.FloatImage{}, nil},
		{"oversize axis", &openexr.FloatImage{Rect: image.Rect(0, 0, 1, 65537)}, nil},
		{"oversize byte budget", boundedEXRImage{Uniform: image.NewUniform(color.White), rect: image.Rect(0, 0, 4097, 8192)}, nil},
		{"short color plane", &openexr.FloatImage{Rect: image.Rect(0, 0, 2, 1), R: []float32{1, 2}, G: []float32{3}, B: []float32{4, 5}}, nil},
		{"short alpha plane", &openexr.FloatImage{Rect: image.Rect(0, 0, 1, 1), R: []float32{1}, G: []float32{2}, B: []float32{3}, A: []float32{}}, nil},
		{"options", image.NewGray(image.Rect(0, 0, 1, 1)), &picsetgo.EncodeOptions{FormatOptions: 42}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var w bytes.Buffer
			err := picsetgo.Encode(&w, &picsetgo.Image{Image: tc.img}, "openexr", tc.opts)
			if err == nil || w.Len() != 0 {
				t.Fatalf("encode returned %v with %d output bytes", err, w.Len())
			}
			if tc.opts != nil && !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
				t.Fatalf("encode returned %v, want ErrInvalidEncodeOptions", err)
			}
		})
	}
}

func TestExportOpenEXRDetectsShortWrite(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	if err := picsetgo.Encode(shortEXRWriter{}, img, "openexr", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("encode returned %v, want io.ErrShortWrite", err)
	}
}

type shortEXRWriter struct{}

func (shortEXRWriter) Write([]byte) (int, error) { return 0, nil }

func exportOpenEXR(t *testing.T, source *picsetgo.Image) *picsetgo.Image {
	t.Helper()
	data, err := picsetgo.EncodeBytes(source, "openexr", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestExportBC6HRetainsHDRAndAssociatesAlpha(t *testing.T) {
	// Binary16 samples for 4, -2 and 0.5. The offset bounds also exercise
	// conversion from source coordinates to the zero-based EXR data window.
	texture := &dds.FloatImage{Rect: image.Rect(3, 4, 4, 5), Pix: []uint16{0x4400, 0xc000, 0x3800}}
	swizzled := &ktx2.FloatImage{Alpha: []uint16{0x3800}}
	swizzled.Rect, swizzled.Pix = texture.Rect, texture.Pix
	for _, tc := range []struct {
		name string
		src  image.Image
		want [4]float32
	}{
		{"DDS", texture, [4]float32{4, -2, 0.5, 1}},
		{"KTX2 with swizzled alpha", swizzled, [4]float32{2, -1, 0.25, 0.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := exportOpenEXR(t, &picsetgo.Image{Image: tc.src}).Image.(*openexr.FloatImage)
			r, g, b, a := got.RGBAFloat32At(0, 0)
			if pixel := [4]float32{r, g, b, a}; pixel != tc.want {
				t.Fatalf("exported linear RGBA = %v, want %v", pixel, tc.want)
			}
		})
	}
}
