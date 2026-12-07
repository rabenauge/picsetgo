package amigaplanar_test

import (
	"context"
	"image"
	"image/color"
	"reflect"
	"testing"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
)

type conversionImageWrapper struct{ image.Image }

func TestAmigaConversionSourceRepresentations(t *testing.T) {
	for _, c := range []color.NRGBA{{R: 23, G: 41, B: 98, A: 128}, {R: 255, G: 32, B: 94}, {R: 23, G: 41, B: 98, A: 255}} {
		n := image.NewNRGBA(image.Rect(5, 7, 6, 8))
		n.SetNRGBA(5, 7, c)
		wide := color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257}
		inputs := []image.Image{conversionImageWrapper{n}}
		for _, entry := range []color.Color{c, &c, wide, &wide} {
			inputs = append(inputs, image.NewPaletted(n.Bounds(), color.Palette{entry}))
		}
		want, e := planar.ConvertContext(context.Background(), n, planar.Profile{}, planar.ConvertOptions{})
		if e != nil {
			t.Fatal(e)
		}
		analysis, e := planar.AnalyzeContext(context.Background(), n, planar.Profile{})
		if e != nil {
			t.Fatal(e)
		}
		for _, img := range inputs {
			got, e := planar.ConvertContext(context.Background(), img, planar.Profile{}, planar.ConvertOptions{})
			if e != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%T / %v conversion changed straight RGB/alpha: %v; got %+v, want %+v", img, c, e, got, want)
			}
			gotAnalysis, e := planar.AnalyzeContext(context.Background(), img, planar.Profile{})
			if e != nil || !reflect.DeepEqual(gotAnalysis, analysis) {
				t.Errorf("%T / %v analysis changed: %v; got %+v, want %+v", img, c, e, gotAnalysis, analysis)
			}
		}
	}
}
