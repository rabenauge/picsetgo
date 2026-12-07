package atarist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"reflect"
	"testing"
)

type conversionReferenceCase struct {
	Name   string
	Target Target
	Input  struct {
		Width, Height int
		RGBA          []byte
	}
	Options  ConvertOptions
	Analysis json.RawMessage
	Expected struct {
		Accepted                                 bool
		Width, Height                            int
		Palette                                  []struct{ R, G, B byte }
		Profile                                  Profile
		IndicesSHA256, RGBASHA256, EncodedSHA256 string
		EncodedBytes                             int
		Steps                                    []Step
		Components                               map[string]struct {
			Bytes  int
			SHA256 string
		}
		Metadata json.RawMessage
		Warnings []Warning
	}
}

func conversionReference(t *testing.T) []conversionReferenceCase {
	t.Helper()
	var v struct {
		Cases                 []conversionReferenceCase
		InstalledBackingDrift []string
	}
	loadReference(t, "conversion-cases.json", &v)
	if len(v.Cases) != 230 || len(v.InstalledBackingDrift) != 0 {
		t.Fatal("actual conversion scope changed", len(v.Cases), v.InstalledBackingDrift)
	}
	return v.Cases
}
func TestAtariSTConvertActualOriginal(t *testing.T) {
	for _, c := range conversionReference(t) {
		t.Run(c.Name, func(t *testing.T) {
			img := image.NewNRGBA(image.Rect(0, 0, c.Input.Width, c.Input.Height))
			copy(img.Pix, c.Input.RGBA)
			before := exportHash(img.Pix)
			optionsBefore := canonicalExport(t, c.Options)
			targetBefore := canonicalExport(t, c.Target)
			analysis, e := AnalyzeContext(context.Background(), img, c.Target)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(canonicalExport(t, analysis), canonicalExport(t, c.Analysis)) {
				t.Fatal("actual analysis differs", analysis, string(c.Analysis))
			}
			got, e := ConvertContext(context.Background(), img, c.Target, c.Options)
			if before != exportHash(img.Pix) || !reflect.DeepEqual(optionsBefore, canonicalExport(t, c.Options)) || !reflect.DeepEqual(targetBefore, canonicalExport(t, c.Target)) {
				t.Fatal("conversion mutated borrowed source/options")
			}
			if !c.Expected.Accepted {
				if e == nil {
					t.Fatal("actual rejected conversion accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if got.Raster.Width != c.Expected.Width || got.Raster.Height != c.Expected.Height || got.Raster.ModeID != c.Target.ModeID || len(got.Raster.Palette) != len(c.Expected.Palette) {
				t.Fatal("actual geometry/palette shape differs", got.Raster.Width, got.Raster.Height, len(got.Raster.Palette), len(c.Expected.Palette))
			}
			for i, p := range c.Expected.Palette {
				if got.Raster.Palette[i] != (color.NRGBA{R: p.R, G: p.G, B: p.B, A: 255}) {
					t.Fatal("actual hardware palette differs", i, got.Raster.Palette[i], p)
				}
			}
			if exportHash(got.Raster.Indices) != c.Expected.IndicesSHA256 || got.Preview == nil || exportHash(got.Preview.Pix) != c.Expected.RGBASHA256 {
				t.Fatal("actual conversion indices/preview differ")
			}
			if !reflect.DeepEqual(canonicalExport(t, got.Raster.Profile), canonicalExport(t, c.Expected.Profile)) || !reflect.DeepEqual(canonicalExport(t, got.Steps), canonicalExport(t, c.Expected.Steps)) {
				t.Fatal("actual conversion profile/report differs", got.Steps, c.Expected.Steps)
			}
			var encoded bytes.Buffer
			if _, e = EncodeContext(context.Background(), &encoded, got.Raster, c.Target.FormatID, EncodeOptions{}); e != nil {
				t.Fatal(e)
			}
			if encoded.Len() != c.Expected.EncodedBytes || exportHash(encoded.Bytes()) != c.Expected.EncodedSHA256 {
				t.Fatal("actual converted encoding differs")
			}
			if c.Target.FormatID == "atari-st.raw-planar" {
				if x, ok := c.Expected.Components["screen"]; !ok || x.Bytes != encoded.Len() || x.SHA256 != exportHash(encoded.Bytes()) {
					t.Fatal("raw native component differs")
				}
			} else {
				d, e := DecodeContext(context.Background(), encoded.Bytes(), Options{FormatID: c.Target.FormatID, Profile: &c.Target.Profile})
				if e != nil {
					t.Fatal(e)
				}
				if len(d.Components) != len(c.Expected.Components) {
					t.Fatal("actual native components missing")
				}
				for name, want := range c.Expected.Components {
					if len(d.Components[name]) != want.Bytes || exportHash(d.Components[name]) != want.SHA256 {
						t.Fatal("actual native component differs", name)
					}
				}
				if !reflect.DeepEqual(canonicalExport(t, d.Metadata), canonicalExport(t, c.Expected.Metadata)) || !reflect.DeepEqual(canonicalExport(t, d.Warnings), canonicalExport(t, c.Expected.Warnings)) {
					t.Fatal("canonical native metadata differs")
				}
			}
			previewHash := exportHash(got.Preview.Pix)
			indicesHash := exportHash(got.Raster.Indices)
			img.Pix[0] ^= 255
			if exportHash(got.Preview.Pix) != previewHash || exportHash(got.Raster.Indices) != indicesHash {
				t.Fatal("owned conversion aliases source pixels")
			}
			if c.Target.Profile.Interlaced != nil && got.Raster.Profile.Interlaced == c.Target.Profile.Interlaced {
				t.Fatal("owned conversion aliases profile pointer")
			}
		})
	}
}

type conversionInvalidImage struct {
	bounds image.Rectangle
	valid  bool
}

func (i conversionInvalidImage) Bounds() image.Rectangle { return i.bounds }
func (i conversionInvalidImage) ColorModel() color.Model { return color.NRGBAModel }
func (i conversionInvalidImage) At(int, int) color.Color { return color.NRGBA{A: 255} }
func (i conversionInvalidImage) Valid() bool             { return i.valid }
func TestAtariSTConvertBoundsCancellationOwnership(t *testing.T) {
	target := Target{FormatID: "atari-st.degas", ModeID: "st-low", Profile: Profile{Hardware: "st", VideoStandard: "pal"}}
	img := image.NewNRGBA(image.Rect(0, 0, 17, 3))
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = byte(i * 73)
	}
	options := ConvertOptions{Resize: "nearest"}
	if AnalysisBytes() < 2<<20 || AnalysisBytes() > 4<<20 {
		t.Fatal("analysis allowance contract")
	}
	if n, e := ConversionBytes(17, 3); e != nil || n < 5<<20 || n > 32<<20 {
		t.Fatal("conversion allowance contract", n, e)
	}
	for _, size := range [][2]int{{0, 1}, {1, 0}, {16385, 1}, {16384, 16384}} {
		if _, e := ConversionBytes(size[0], size[1]); e == nil {
			t.Fatal("invalid allowance shape", size)
		}
	}
	var nilImage *image.NRGBA
	for _, bad := range []image.Image{nil, nilImage, image.NewNRGBA(image.Rectangle{}), conversionInvalidImage{bounds: image.Rect(0, 0, 16385, 1), valid: true}, conversionInvalidImage{bounds: image.Rect(0, 0, 3, 3)}} {
		if _, e := AnalyzeContext(context.Background(), bad, target); e == nil {
			t.Fatal("invalid analysis source accepted")
		}
		if _, e := ConvertContext(context.Background(), bad, target, options); e == nil {
			t.Fatal("invalid conversion source accepted")
		}
	}
	if _, e := AnalyzeContext(nil, img, target); e == nil {
		t.Fatal("nil analysis context accepted")
	}
	if _, e := ConvertContext(nil, img, target, options); e == nil {
		t.Fatal("nil conversion context accepted")
	}
	for _, o := range []ConvertOptions{{Resize: "bad"}, {Resize: "nearest", Dither: "bad"}, {Resize: "none"}} {
		if _, e := ConvertContext(context.Background(), img, target, o); e == nil {
			t.Fatal("invalid conversion options accepted", o)
		}
	}
	for _, operation := range []string{"analysis", "conversion"} {
		ctx := &exportPollContext{Context: context.Background(), remaining: 3}
		var e error
		if operation == "analysis" {
			_, e = AnalyzeContext(ctx, img, target)
		} else {
			_, e = ConvertContext(ctx, img, target, options)
		}
		if !errors.Is(e, context.Canceled) {
			t.Fatal("active operation ignored cancellation", operation, e)
		}
	}
	origin := image.NewNRGBA(image.Rect(7, 13, 24, 16))
	copy(origin.Pix, img.Pix)
	a, e := ConvertContext(context.Background(), img, target, options)
	if e != nil {
		t.Fatal(e)
	}
	b, e := ConvertContext(context.Background(), origin, target, options)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(a.Raster.Indices, b.Raster.Indices) || !bytes.Equal(a.Preview.Pix, b.Preview.Pix) {
		t.Fatal("nonzero image origin changed sampling")
	}
}
