package decoded_test

import (
	"bytes"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/decoded"
	"github.com/rabenauge/picsetgo/metadata/iff"
)

func TestPolicyEncodePreservesCallerAndRejectsStrictLoss(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 2)), Meta: map[string]any{"title": "discard", "author": "Ada", "annotations": []string{"secret"}}}
	src := &metadata.Metadata{Fields: metadata.Fields{"title": {"selected"}, "authors": {"Ada"}, "description": {"unmapped"}}}
	opts := decoded.EncodeOptions{Source: src, Transfer: metadata.ConversionOptions{Policy: metadata.PolicyPrivacy}}
	out, plan, err := decoded.EncodeBytes(t.Context(), &r, img, "ilbm", opts)
	if err != nil || len(plan.Patch) != 1 || bytes.Contains(out, []byte("Ada")) || bytes.Contains(out, []byte("secret")) {
		t.Fatalf("privacy: %v %+v", err, plan)
	}
	m, err := r.Read(t.Context(), "iff", bytes.NewReader(out))
	if err != nil || !slices.Equal(m.Fields["title"], []string{"selected"}) {
		t.Fatalf("metadata: %v %v", m, err)
	}
	if img.Meta["author"] != "Ada" || img.Meta["title"] != "discard" {
		t.Fatal("mutated image")
	}
	opts.Transfer.Policy = metadata.PolicyStrict
	out, plan, err = decoded.EncodeBytes(t.Context(), &r, img, "ilbm", opts)
	if err == nil || out != nil || len(plan.Skipped) != 1 {
		t.Fatalf("strict: %v %+v", err, plan)
	}
}

func TestTechnicalPreservesNativeHotspot(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	img := &picsetgo.Image{Format: "ilbm", Image: image.NewGray(image.Rect(0, 0, 2, 2)), Meta: map[string]any{"grabX": 1, "grabY": 0, "author": "Ada"}}
	for _, policy := range []metadata.Policy{metadata.PolicyTechnical, metadata.PolicyPreserve, metadata.PolicyNone} {
		opts := decoded.EncodeOptions{Source: &metadata.Metadata{Format: "iff"}, Transfer: metadata.ConversionOptions{Policy: policy}}
		out, _, err := decoded.EncodeBytes(t.Context(), &r, img, "ilbm", opts)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out, []byte("GRAB")) != (policy != metadata.PolicyNone) {
			t.Errorf("hotspot policy %s", policy)
		}
	}
}

func TestConversionWithoutPlaybackReader(t *testing.T) {
	var r metadata.Registry
	frame := image.NewGray(image.Rect(0, 0, 2, 2))
	img := &picsetgo.Image{Image: frame, Frames: []picsetgo.AnimationFrame{{Image: frame, Delay: 1}, {Image: frame, Delay: 2}}}
	src := &metadata.Metadata{Animation: &metadata.AnimationMetadata{FrameCount: 2, FrameDurations: []float64{10, 20}}}
	data, plan, err := decoded.EncodeBytes(t.Context(), &r, img, "gif", decoded.EncodeOptions{Source: src, Transfer: metadata.ConversionOptions{Policy: metadata.PolicyStrict}})
	if err != nil || len(data) == 0 || len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "verify") || src.Animation == nil {
		t.Fatalf("cannot infer animation loss without a reader: %+v %v", plan, err)
	}
}
