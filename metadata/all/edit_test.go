package all_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestMergePolicies(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Fields: metadata.Fields{"title": {"new"}, "authors": {"Ada", "Jean", "Jean"}, "gpsLatitude": {"0"}, "copyright": {"holder"}}}
	dst := &metadata.Metadata{Format: "jpeg", Fields: metadata.Fields{"title": {""}, "authors": {"Ada", "Max"}}}
	for _, tc := range []struct {
		mode    metadata.MergeMode
		title   string
		authors []string
	}{
		{"", "", []string{"Ada", "Max"}},
		{metadata.MergeKeep, "", []string{"Ada", "Max"}},
		{metadata.MergeReplace, "new", []string{"Ada", "Jean", "Jean"}},
		{metadata.MergeUnion, "", []string{"Ada", "Max", "Jean"}},
	} {
		plan, err := r.PlanMerge(src, dst, tc.mode, metadata.EditOptions{})
		if err != nil || !slices.Equal(plan.Conflicts, []metadata.Field{"authors", "title"}) {
			t.Fatal(plan, err)
		}
		c, _ := r.Capabilities("jpeg")
		got, err := c.Apply(dst.Fields, plan.Patch)
		if err != nil || got["copyright"][0] != "holder" || got["gpsLatitude"] != nil || !slices.Equal(got["authors"], tc.authors) || got["title"][0] != tc.title {
			t.Fatal(got, err)
		}
		again, err := r.PlanMerge(src, &metadata.Metadata{Format: "jpeg", Fields: got}, tc.mode, metadata.EditOptions{})
		if err != nil || len(again.Patch) != 0 {
			t.Fatal(again, err)
		}
	}
	plan, err := r.PlanMerge(src, dst, metadata.MergeError, metadata.EditOptions{})
	if !errors.Is(err, metadata.ErrConflict) || plan.Patch != nil || len(plan.Conflicts) != 2 {
		t.Fatal(plan, err)
	}
	plan, err = r.PlanMerge(src, dst, metadata.MergeReplace, metadata.EditOptions{Groups: []metadata.FieldGroup{metadata.GroupGPS}})
	if err != nil || len(plan.Patch) != 1 || plan.Patch[0].Field != metadata.GPSLatitude {
		t.Fatal(plan, err)
	}
	src.Fields["gpsLatitude"][0] = "1"
	if plan.Patch[0].Values[0] != "0" || dst.Fields["title"][0] != "" {
		t.Fatal("inputs and patch must be independent")
	}
}

func TestClearAndEditSafety(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	m := &metadata.Metadata{Format: "png", Fields: metadata.Fields{"title": {"text"}, "copyright": {"©"}, "cameraSerial": {"123"}, "orientation": {"6"}, "unknown": {"value"}, "custom": {"a=b"}, "gpsLongitude": {"10"}}}
	for _, o := range []metadata.EditOptions{{}, {Groups: []metadata.FieldGroup{"typo"}}, {Fields: []metadata.Field{"orientation"}}, {Groups: []metadata.FieldGroup{"technical"}}, {All: true, Fields: []metadata.Field{"title"}}} {
		if p, err := r.PlanClear(m, o); !errors.Is(err, metadata.ErrInvalidPatch) || p.Patch != nil {
			t.Fatal(o, p, err)
		}
	}
	plan, err := r.PlanClear(m, metadata.EditOptions{Groups: []metadata.FieldGroup{metadata.GroupDescriptive, metadata.GroupGPS}, Fields: []metadata.Field{"title"}})
	if err != nil || !reflect.DeepEqual(plan.Patch, metadata.Patch{{Op: metadata.Remove, Field: "gpsLongitude"}, {Op: metadata.Remove, Field: "title"}}) {
		t.Fatal(plan, err)
	}
	plan, err = r.PlanClear(m, metadata.EditOptions{All: true})
	if err != nil || len(plan.Patch) != 5 {
		t.Fatal(plan, err)
	}
	c, _ := r.Capabilities("png")
	got, err := c.Apply(m.Fields, plan.Patch)
	if err != nil || got["orientation"][0] != "6" || got["unknown"][0] != "value" || len(got) != 2 {
		t.Fatal(got, err)
	}
	for _, strict := range []bool{false, true} {
		p, err := r.PlanMerge(m, &metadata.Metadata{Format: "iff"}, metadata.MergeReplace, metadata.EditOptions{Strict: strict, All: true})
		if (err != nil) != strict || len(p.Skipped) == 0 || strict != (len(p.Patch) == 0) {
			t.Fatal(p, err)
		}
	}
	if _, err := r.PlanClear(&metadata.Metadata{Format: "astc"}, metadata.EditOptions{All: true}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestFrameEditPlan(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{FrameFields: []metadata.Fields{{"title": {"frame"}}}}
	dst := &metadata.Metadata{Format: "iff", Fields: metadata.Fields{"title": {"global"}}, FrameFields: []metadata.Fields{{"comments": {"comment"}}}}
	i := 0
	o := metadata.EditOptions{Frame: &i, All: true}
	p, err := r.PlanMerge(src, dst, metadata.MergeKeep, o)
	if err != nil || len(p.Patch) != 1 || p.Patch[0].Field != "title" || *p.Patch[0].Frame != 0 {
		t.Fatal(p, err)
	}
	q, err := r.PlanClear(dst, o)
	if err != nil || len(q.Patch) != 1 || q.Patch[0].Field != "comments" || *q.Patch[0].Frame != 0 {
		t.Fatal(q, err)
	}
	i = 1
	if _, err = r.PlanClear(dst, o); err == nil || *q.Patch[0].Frame != 0 {
		t.Fatal(q, err)
	}
}

func TestStrictMergeReportsFrameZero(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{FrameFields: []metadata.Fields{{"title": {"Möwe"}}}}
	dst := &metadata.Metadata{Format: "iff", FrameFields: []metadata.Fields{{}}}
	_, err = r.PlanMerge(src, dst, metadata.MergeKeep, metadata.EditOptions{Frame: new(0), Strict: true})
	if err == nil || !strings.Contains(err.Error(), "frame[0].title") {
		t.Fatal(err)
	}
}
