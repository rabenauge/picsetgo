package amigaplanar_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"reflect"
	"strings"
	"testing"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/formats/amigaraw"
	"github.com/rabenauge/picsetgo/formats/iff"
)

type conversionCase struct {
	Name    string
	Profile planar.Profile
	Input   struct {
		Width, Height int
		RGBA          []byte
	}
	Options   planar.ConvertOptions
	Analysis  json.RawMessage
	Converted struct {
		Width, Height, Planes int
		Palette               []struct{ R, G, B byte }
		Indices, Mask, RGBA   []byte
		Steps                 []planar.ConversionStep
	}
	ErrorCode, Error string
}

func amigaConversionFixture(t *testing.T) ([]conversionCase, []conversionCase) {
	t.Helper()
	var out struct {
		Cases, Errors      []conversionCase
		BackingComparisons int
	}
	loadReference(t, "ts-amiga-conversion.json", &out)
	if len(out.Cases) != 438 || len(out.Errors) != 2 || out.BackingComparisons != 878 {
		t.Fatal("incomplete actual conversion oracle")
	}
	return out.Cases, out.Errors
}
func conversionImage(c conversionCase) *image.NRGBA {
	return &image.NRGBA{Pix: bytes.Clone(c.Input.RGBA), Stride: c.Input.Width * 4, Rect: image.Rect(0, 0, c.Input.Width, c.Input.Height)}
}
func conversionRGBA(r planar.Raster) []byte {
	out := make([]byte, len(r.Indices)*4)
	for i, n := range r.Indices {
		c := r.Palette[n]
		c.A = 255
		if len(r.Mask) > 0 && r.Mask[i] == 0 {
			c.A = 0
		}
		copy(out[i*4:], []byte{c.R, c.G, c.B, c.A})
	}
	return out
}
func TestAmigaConversionActualReferenceAndEncodedPixels(t *testing.T) {
	cases, failures := amigaConversionFixture(t)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			img := conversionImage(c)
			original := bytes.Clone(img.Pix)
			got, e := planar.ConvertContext(context.Background(), img, c.Profile, c.Options)
			if e != nil {
				t.Fatal(e)
			}
			r := got.Raster
			wantIndices := bytes.Clone(c.Converted.Indices)
			wantPalette := make([]color.NRGBA, len(c.Converted.Palette))
			for i, p := range c.Converted.Palette {
				wantPalette[i] = color.NRGBA{R: p.R, G: p.G, B: p.B, A: 255}
			}
			if c.Profile.ModeID == "ocs-ehb" {
				k := len(wantPalette) / 2
				if got.GeneratedBaseColors != k {
					t.Error("EHB actual base selection count changed", got.GeneratedBaseColors, k)
				}
				if k < 32 {
					base := make([]color.NRGBA, 32)
					for i := range base {
						base[i] = wantPalette[0]
					}
					copy(base, wantPalette[:k])
					for i, n := range wantIndices {
						if int(n) >= k {
							wantIndices[i] = 32 + n - byte(k)
						}
					}
					wantPalette = append(base, make([]color.NRGBA, 32)...)
					for i, p := range base {
						wantPalette[32+i] = color.NRGBA{R: p.R >> 1, G: p.G >> 1, B: p.B >> 1, A: 255}
					}
				}
			}
			if r.Width != c.Converted.Width || r.Height != c.Converted.Height || r.Planes != c.Converted.Planes || !reflect.DeepEqual(r.Palette, wantPalette) || !bytes.Equal(r.Indices, wantIndices) || !bytes.Equal(r.Mask, c.Converted.Mask) {
				t.Error("actual conversion raster differs", r.Width, r.Height, r.Planes, len(r.Palette))
			}
			if !bytes.Equal(conversionRGBA(r), c.Converted.RGBA) {
				t.Error("converted visual pixels differ from actual Original")
			}
			if len(got.Steps) < len(c.Converted.Steps) || !reflect.DeepEqual(got.Steps[:min(len(got.Steps), len(c.Converted.Steps))], c.Converted.Steps) {
				t.Error("actual conversion report prefix differs", got.Steps, c.Converted.Steps)
			}
			expectedSteps := len(c.Converted.Steps)
			if c.Profile.ModeID == "ocs-ehb" && got.GeneratedBaseColors < 32 {
				expectedSteps++
				if len(got.Steps) == expectedSteps && got.Steps[expectedSteps-1].Operation != "ehb-registers" {
					t.Error("generated EHB storage normalization not reported")
				}
			}
			if len(got.Steps) != expectedSteps {
				t.Error("unexpected conversion steps", got.Steps)
			}
			if !bytes.Equal(img.Pix, original) {
				t.Error("conversion mutated borrowed source")
			}
			for _, kind := range []string{"ilbm", "row-interleaved", "plane-major"} {
				var encoded bytes.Buffer
				var actual []byte
				if kind == "ilbm" {
					e = iff.EncodeIndexedContext(context.Background(), &encoded, r, c.Profile, "byterun1")
					if e != nil {
						t.Fatal("converted output cannot encode", kind, e)
					}
					decoded, e := (iff.Decoder{}).Decode(encoded.Bytes())
					if e != nil {
						t.Fatal(e)
					}
					for y := 0; y < r.Height; y++ {
						for x := 0; x < r.Width; x++ {
							p := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
							actual = append(actual, p.R, p.G, p.B, p.A)
						}
					}
				} else {
					e = amigaraw.EncodeContext(context.Background(), &encoded, r, c.Profile, kind)
					if e != nil {
						t.Fatal("converted RAW cannot encode", e)
					}
					decoded, e := amigaraw.DecodeContext(context.Background(), encoded.Bytes(), amigaraw.Options{Width: r.Width, Height: r.Height, Planes: r.Planes, Palette: r.Palette, ModeID: c.Profile.ModeID, VideoStandard: c.Profile.VideoStandard, Interlaced: c.Profile.Interlaced, Layout: kind, Mask: len(r.Mask) > 0})
					if e != nil {
						t.Fatal(e)
					}
					actual = decoded.Pixels.Pix
				}
				if !bytes.Equal(actual, c.Converted.RGBA) {
					t.Error("encoded/reopened pixels differ from actual converted preview", kind)
				}
			}
		})
	}
	for _, c := range failures {
		if _, e := planar.ConvertContext(context.Background(), conversionImage(c), c.Profile, c.Options); !errors.Is(e, planar.ErrInvalid) || !strings.Contains(e.Error(), c.Error) {
			t.Error("actual explicit resize failure missing", c.Name, e)
		}
	}
}
func TestAmigaAnalysisActualReference(t *testing.T) {
	cases, failures := amigaConversionFixture(t)
	for _, c := range append(cases, failures...) {
		t.Run(c.Name, func(t *testing.T) {
			got, e := planar.AnalyzeContext(context.Background(), conversionImage(c), c.Profile)
			if e != nil {
				t.Fatal(e)
			}
			wire, e := json.Marshal(got)
			if e != nil {
				t.Fatal(e)
			}
			var actual, expected any
			json.Unmarshal(wire, &actual)
			var source struct {
				Valid  bool  `json:"valid"`
				Issues []any `json:"issues"`
			}
			if e = json.Unmarshal(c.Analysis, &source); e != nil {
				t.Fatal(e)
			}
			ref, _ := json.Marshal(source)
			json.Unmarshal(ref, &expected)
			if !reflect.DeepEqual(actual, expected) {
				t.Error("actual analysis differs", string(wire), string(ref))
			}
		})
	}
}
func TestAmigaConversionOwnersBoundsAndCancellation(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	copy(img.Pix, []byte{255, 0, 0, 127, 0, 255, 0, 128})
	profile := planar.Profile{ModeID: "ocs-indexed"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := planar.ConvertContext(ctx, img, profile, planar.ConvertOptions{}); !errors.Is(e, context.Canceled) {
		t.Error("cancel ignored", e)
	}
	if _, e := planar.AnalyzeContext(ctx, img, profile); !errors.Is(e, context.Canceled) {
		t.Error("analysis cancel ignored", e)
	}
	for _, input := range []image.Image{nil, (*image.NRGBA)(nil), image.NewUniform(color.NRGBA{A: 255}), image.NewNRGBA(image.Rect(0, 0, 0, 1)), image.NewNRGBA64(image.Rect(0, 0, 1, 1))} {
		if v, ok := input.(*image.NRGBA64); ok {
			v.SetNRGBA64(0, 0, color.NRGBA64{R: 1, A: 65535})
		}
		if _, e := planar.ConvertContext(context.Background(), input, profile, planar.ConvertOptions{}); e == nil {
			t.Error("invalid source accepted", reflect.TypeOf(input))
		}
	}
	for _, o := range []planar.ConvertOptions{{Dither: "wrong"}, {Resize: "wrong"}} {
		if _, e := planar.ConvertContext(context.Background(), img, profile, o); e == nil {
			t.Error("invalid option accepted")
		}
	}
	for _, size := range [][2]int{{0, 1}, {1, 0}, {16385, 1}, {4097, 4097}} {
		if _, e := planar.ConversionBytes(size[0], size[1]); e == nil {
			t.Error("invalid memory geometry accepted", size)
		}
	}
	if n, e := planar.ConversionBytes(2048, 2048); e != nil || n < 6*2048*2048 || n > 64<<20 {
		t.Error("conversion reservation missing or unexpectedly unbounded", n, e)
	}
	if n, e := planar.AnalysisBytes(2048, 2048); e != nil || n < 2<<20 || n > 4<<20 {
		t.Error("analysis reservation missing/unbounded", n, e)
	}
	a, e := planar.ConvertContext(context.Background(), img, profile, planar.ConvertOptions{})
	if e != nil {
		t.Fatal(e)
	}
	saved := bytes.Clone(a.Raster.Indices)
	a.Raster.Indices[0] ^= 1
	b, e := planar.ConvertContext(context.Background(), img, profile, planar.ConvertOptions{})
	if e != nil || !bytes.Equal(b.Raster.Indices, saved) {
		t.Error("result ownership shared across conversions", e)
	}
}
