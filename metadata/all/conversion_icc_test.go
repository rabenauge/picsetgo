package all_test

import (
	"bytes"
	"errors"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/avif"
	_ "github.com/rabenauge/picsetgo/formats/gif"
	_ "github.com/rabenauge/picsetgo/formats/jpeg"
	_ "github.com/rabenauge/picsetgo/formats/png"
	_ "github.com/rabenauge/picsetgo/formats/tiff"
	_ "github.com/rabenauge/picsetgo/formats/webp"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestICCConversion(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 16, 16))}
	rgb := testProfile("RGB ", "Studio", 150000)
	src := &metadata.Metadata{
		Format: "png",
		Color:  &metadata.ColorMetadata{ICCProfile: rgb},
		Fields: metadata.Fields{metadata.Title: {"Sea"}},
	}
	strict := metadata.ConversionOptions{Policy: metadata.PolicyStrict}
	for _, target := range []string{"png", "jpeg", "tiff", "webp", "avif"} {
		t.Run(target, func(t *testing.T) {
			out, plan, err := decoded.EncodeBytes(t.Context(), r, img, target, decoded.EncodeOptions{Source: src, Transfer: strict})
			if err != nil || len(plan.Skipped) != 0 || !plan.CopyICC {
				t.Fatalf("%v %+v", err, plan)
			}
			got, err := r.Read(t.Context(), target, bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if got.Color == nil || !bytes.Equal(got.Color.ICCProfile, rgb) {
				t.Error("lost RGB profile")
			}
			if title := got.Fields[metadata.Title]; len(title) != 1 || title[0] != "Sea" {
				t.Errorf("title = %v", title)
			}
			back, err := picsetgo.Decode(out)
			if err != nil {
				t.Fatal(err)
			}
			png, _, err := decoded.EncodeBytes(t.Context(), r, back, "png", decoded.EncodeOptions{
				Source: got, Transfer: strict,
			})
			if err != nil {
				t.Fatal(err)
			}
			returned, err := r.Read(t.Context(), "png", bytes.NewReader(png))
			if err != nil || returned.Color == nil || !bytes.Equal(returned.Color.ICCProfile, rgb) {
				t.Fatalf("lost RGB profile on return to PNG: %v", err)
			}
		})
	}
}

func TestICCConversionPolicySelection(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 3, 2))}
	gray := testProfile("GRAY", "Gray", 256)
	src := &metadata.Metadata{Format: "png", Color: &metadata.ColorMetadata{ICCProfile: gray}}
	for _, tc := range []struct {
		opts metadata.ConversionOptions
		keep bool
	}{
		{metadata.ConversionOptions{Policy: "preserve"}, true},
		{metadata.ConversionOptions{Policy: "technical"}, true},
		{metadata.ConversionOptions{Policy: "strict"}, true},
		{metadata.ConversionOptions{Policy: "strict", Fields: []metadata.Field{"title"}}, false},
		{metadata.ConversionOptions{Policy: "custom", Fields: []metadata.Field{"title"}}, false},
		{metadata.ConversionOptions{Policy: "privacy", Strict: true}, false},
		{metadata.ConversionOptions{Policy: "none"}, false},
		{metadata.ConversionOptions{Policy: "descriptive"}, false},
		{metadata.ConversionOptions{Policy: "copyright-only"}, false},
	} {
		out, plan, err := decoded.EncodeBytes(t.Context(), r, img, "png", decoded.EncodeOptions{Source: src, Transfer: tc.opts})
		if err != nil || len(plan.Skipped) != 0 || len(plan.Patch) != 0 || plan.CopyICC != tc.keep {
			t.Fatalf("%+v: %v %+v", tc.opts, err, plan)
		}
		got, err := r.Read(t.Context(), "png", bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		var profile []byte
		if got.Color != nil {
			profile = got.Color.ICCProfile
		}
		if tc.keep && !bytes.Equal(profile, gray) || !tc.keep && len(profile) > 0 {
			t.Errorf("%+v: profile size %d", tc.opts, len(profile))
		}
	}
}

func TestICCConversionLoss(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 16, 16))}
	rgb := testProfile("RGB ", "Studio", 256)
	for _, tc := range []struct {
		name, source, model, target string
		profile                     []byte
		reason                      error
	}{
		{"no writer", "png", "RGB", "gif", rgb, metadata.ErrUnsupported},
		{"invalid", "png", "RGB", "png", []byte("invalid"), metadata.ErrInvalidPatch},
		{"source mismatch", "png", "Gray", "png", rgb, metadata.ErrInvalidPatch},
		{"destination mismatch", "png", "Gray", "webp", testProfile("GRAY", "Gray", 256), metadata.ErrInvalidPatch},
		{"rendered preview", "jpegxl", "RGB", "png", rgb, metadata.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := &metadata.Metadata{
				Format:    tc.source,
				Technical: &metadata.TechnicalMetadata{ColorModel: tc.model},
				Color:     &metadata.ColorMetadata{ICCProfile: tc.profile},
				Fields:    metadata.Fields{"comments": {"Keep"}},
			}
			for _, opt := range []metadata.ConversionOptions{{Policy: "preserve"}, {Policy: "strict"}, {Policy: "preserve", Strict: true}} {
				out, plan, err := decoded.EncodeBytes(t.Context(), r, img, tc.target, decoded.EncodeOptions{Source: src, Transfer: opt})
				if plan.CopyICC || len(plan.Skipped) != 1 || plan.Skipped[0].Field != "iccProfile" || plan.Skipped[0].Reason == "" {
					t.Fatalf("missing ICC diagnostic: %+v %v", plan, err)
				}
				if opt.Strict || opt.Policy == "strict" {
					if !errors.Is(err, tc.reason) || out != nil || len(plan.Patch) > 0 {
						t.Fatalf("strict returned %d bytes: %+v %v", len(out), plan, err)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				got, err := r.Read(t.Context(), tc.target, bytes.NewReader(out))
				if err != nil {
					t.Fatal(err)
				}
				if got.Color != nil && len(got.Color.ICCProfile) > 0 {
					t.Error("assigned incompatible profile")
				}
				if c := got.Fields["comments"]; len(c) != 1 || c[0] != "Keep" {
					t.Errorf("lost comment: %v", c)
				}
			}
		})
	}
}

func TestICCConversionKnownColorModels(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "png", Color: &metadata.ColorMetadata{ICCProfile: testProfile("GRAY", "Gray", 256)}}
	for _, dst := range []*metadata.Metadata{
		{Format: "jpeg", Technical: &metadata.TechnicalMetadata{ColorModel: "YCbCr"}},
		{Format: "webp", Technical: &metadata.TechnicalMetadata{ColorModel: "YCbCrA"}},
		{Format: "avif", Technical: &metadata.TechnicalMetadata{ChannelCount: 3}},
	} {
		plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: metadata.PolicyStrict})
		if !errors.Is(err, metadata.ErrInvalidPatch) || plan.CopyICC || len(plan.Skipped) != 1 {
			t.Errorf("%s accepted a Gray profile: %+v %v", dst.Format, plan, err)
		}
	}
}
