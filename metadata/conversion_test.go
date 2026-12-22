package metadata_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
	pngmeta "github.com/rabenauge/picsetgo/metadata/png"
)

func TestConversionPolicies(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(pngmeta.Adapter{}); err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "png", Fields: metadata.Fields{
		"title": {"View"}, "authors": {"Ada", "Lee"}, "comments": {"secret"}, "copyright": {"CC"}, "software": {"Camera"}, "description": {"desc"}, "keywords": {"city"}, "pixelAspectRatio": {"10:11"},
	}}
	dst := &metadata.Metadata{Format: "png"}
	for _, tc := range []struct {
		policy       metadata.Policy
		fields, want []metadata.Field
	}{
		{"preserve", nil, []metadata.Field{"authors", "comments", "copyright", "description", "keywords", "pixelAspectRatio", "software", "title"}},
		{"none", nil, nil},
		{"descriptive", nil, []metadata.Field{"authors", "comments", "copyright", "description", "keywords", "software", "title"}},
		{"technical", nil, []metadata.Field{"pixelAspectRatio"}},
		{"copyright-only", nil, []metadata.Field{"copyright"}},
		{"privacy", nil, []metadata.Field{"copyright", "pixelAspectRatio", "title"}},
		{"custom", []metadata.Field{"title", "comments"}, []metadata.Field{"comments", "title"}},
		{"strict", []metadata.Field{"title"}, []metadata.Field{"title"}},
	} {
		t.Run(string(tc.policy), func(t *testing.T) {
			plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: tc.policy, Fields: tc.fields})
			if err != nil || len(plan.Skipped) != 0 {
				t.Fatalf("plan %+v %v", plan, err)
			}
			var got []metadata.Field
			for _, c := range plan.Patch {
				if c.Op != metadata.Set || !reflect.DeepEqual(c.Values, src.Fields[c.Field]) {
					t.Fatalf("wrong change: %+v", c)
				}
				got = append(got, c.Field)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestConversionConstraints(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "png", Fields: metadata.Fields{"title": {"A"}, "authors": {"Björk"}, "pixelsPerMeter": {"6000:3000"}, "orientation": {"lu"}}}
	dst := &metadata.Metadata{Format: "iff"}
	plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: "preserve"})
	if err != nil || len(plan.Skipped) != 3 || len(plan.Patch) != 2 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if plan.Patch[0].Field != "pixelAspectRatio" || !slices.Equal(plan.Patch[0].Values, []string{"1:2"}) {
		t.Fatalf("density mapping %+v", plan)
	}
	for _, opts := range []metadata.ConversionOptions{{Policy: "strict"}, {Policy: "custom", Fields: []metadata.Field{"title", "authors"}, Strict: true}} {
		plan, err := r.PlanConversion(src, dst, opts)
		if err == nil || len(plan.Patch) != 0 || len(plan.Skipped) == 0 {
			t.Fatalf("strict accepted loss: %+v %v", plan, err)
		}
	}
	for _, opts := range []metadata.ConversionOptions{{Policy: "invalid"}, {Policy: "custom"}, {Policy: "privacy", Fields: []metadata.Field{"authors"}}, {Policy: "custom", Fields: []metadata.Field{"titel"}}} {
		if _, err := r.PlanConversion(src, dst, opts); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("invalid options %+v: %v", opts, err)
		}
	}
}

func TestConversionFrameScope(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "iff", FrameFields: []metadata.Fields{{"authors": {"Ada"}}, {"title": {"second"}}}}
	dst := &metadata.Metadata{Format: "iff", FrameFields: []metadata.Fields{{}}}
	plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: "preserve"})
	if err != nil || len(plan.Patch) != 1 || plan.Patch[0].Frame == nil || *plan.Patch[0].Frame != 0 || len(plan.Skipped) != 1 {
		t.Fatalf("frame scopes %+v, %v", plan, err)
	}
}

func TestStrictRejectsConflictingPhysicalDimensions(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(pngmeta.Adapter{}); err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Fields: metadata.Fields{metadata.PixelAspectRatio: {"1:1"}, metadata.PixelsPerMeter: {"6000:3000"}}}
	dst := &metadata.Metadata{Format: "png"}
	plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: metadata.PolicyStrict})
	if err == nil || len(plan.Patch) != 0 || len(plan.Skipped) != 1 {
		t.Fatalf("conflicting pHYs values: %+v %v", plan, err)
	}
}

func TestConversionWarningsSeparateFromSkippedFields(t *testing.T) {
	var r metadata.Registry
	src := &metadata.Metadata{
		Previews:  make([]metadata.PreviewInfo, 2),
		Animation: &metadata.AnimationMetadata{FrameCount: 3, FrameDurations: []float64{25, 25, 25}, LoopMode: "infinite"},
	}
	dst := &metadata.Metadata{Format: "gif", Previews: make([]metadata.PreviewInfo, 1),
		Animation: &metadata.AnimationMetadata{FrameCount: 2, FrameDurations: []float64{20, 30}, LoopCount: new(uint32(0))},
	}
	plan, err := r.PlanConversion(src, dst, metadata.ConversionOptions{Policy: metadata.PolicyStrict})
	if err != nil || len(plan.Skipped) != 0 || len(plan.Warnings) != 3 {
		t.Fatalf("expected separate warnings for previews, frame count and timing: %+v %v", plan, err)
	}
	warnings := strings.Join(plan.Warnings, "\n")
	for _, want := range []string{"preview", "frame count", "frame[0]"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("missing %q in %s", want, warnings)
		}
	}
	dst.Animation = src.Animation
	for _, opts := range []metadata.ConversionOptions{{Policy: "none"}, {Policy: "privacy"}, {Policy: "strict", Fields: []metadata.Field{"title"}}} {
		plan, err := r.PlanConversion(src, dst, opts)
		if err != nil || len(plan.Warnings) != 0 {
			t.Errorf("intentional exclusion %+v: %+v %v", opts, plan, err)
		}
	}
}

func TestSkippedFrameZeroAndGlobalFields(t *testing.T) {
	var r metadata.Registry
	src := &metadata.Metadata{Fields: metadata.Fields{"title": {"outer"}}, FrameFields: []metadata.Fields{{"title": {"first"}}, {"title": {"second"}}}}
	plan, err := r.PlanConversion(src, &metadata.Metadata{Format: "gif"}, metadata.ConversionOptions{Policy: metadata.PolicyPreserve})
	if err != nil || len(plan.Skipped) != 3 {
		t.Fatalf("%+v %v", plan, err)
	}
	for i, want := range []string{"title", "frame[0].title", "frame[1].title"} {
		if got := plan.Skipped[i].Path(); got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
}
