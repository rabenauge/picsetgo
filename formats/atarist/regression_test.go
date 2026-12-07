package atarist

import (
	"bytes"
	"context"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo/formats/degas"
)

func TestNEORejectsTruncatedAnimationBeforeWriting(t *testing.T) {
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000)}
	for _, size := range []int{9, 40} {
		r.ColorAnimation = make([]byte, size)
		var out bytes.Buffer
		if _, err := EncodeContext(context.Background(), &out, r, "atari-st.neochrome", EncodeOptions{}); err == nil || out.Len() != 0 {
			t.Fatalf("animation of %d bytes silently truncated: err=%v bytes=%d", size, err, out.Len())
		}
	}
}

func TestDEGASMonochromePolarity(t *testing.T) {
	for _, format := range []string{"atari-st.degas", "atari-st.degas-compressed"} {
		for _, inverse := range []bool{false, true} {
			r := Raster{ModeID: "st-high", Width: 640, Height: 400, Indices: make([]byte, 640*400)}
			if inverse {
				r.Palette = []color.NRGBA{{R: 255, G: 255, B: 255, A: 255}}
			}
			r.Indices[1] = 1
			var out bytes.Buffer
			if _, err := EncodeContext(context.Background(), &out, r, format, EncodeOptions{}); err != nil {
				t.Fatal(err)
			}
			got, err := DecodeContext(context.Background(), out.Bytes(), Options{FormatID: format})
			if err != nil {
				t.Fatal(err)
			}
			legacy, err := (degas.Decoder{}).Decode(out.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			for x := 0; x < 2; x++ {
				want := color.NRGBAModel.Convert(legacy.At(x, 0))
				if got.Pixels.At(x, 0) != want {
					t.Fatalf("%s inverse=%v pixel%d: got%v want%v", format, inverse, x, got.Pixels.At(x, 0), want)
				}
			}
		}
	}
}

func TestDecodedProfileMatchesPaletteForReexport(t *testing.T) {
	for _, hardware := range []string{"st", "ste"} {
		r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000),
			Palette: []color.NRGBA{{R: 17, G: 34, B: 51, A: 255}}, Profile: Profile{Hardware: hardware}}
		var original bytes.Buffer
		if _, err := EncodeContext(context.Background(), &original, r, "atari-st.degas", EncodeOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, profile := range []*Profile{nil, {}, {Hardware: "st"}} {
			d, err := DecodeContext(context.Background(), original.Bytes(), Options{Profile: profile})
			if err != nil {
				t.Fatal(err)
			}
			if d.Profile.Hardware != hardware || d.Profile.VideoStandard != "pal" {
				t.Errorf("palette hardware=%s, decoded profile=%+v", hardware, d.Profile)
			}
			var out bytes.Buffer
			_, err = EncodeContext(context.Background(), &out, Raster{ModeID: d.ModeID, Width: d.Width, Height: d.Height, Indices: d.Indices, Palette: d.Palette, Profile: d.Profile}, d.FormatID, EncodeOptions{})
			if err != nil || !bytes.Equal(original.Bytes(), out.Bytes()) {
				t.Errorf("decoded profile changed re-export: %v", err)
			}
		}
	}
}
