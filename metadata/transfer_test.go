package metadata_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
)

func TestMapToFormat(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	fields := metadata.Fields{
		metadata.Title: {""}, metadata.Authors: {"Björk"}, metadata.Comments: {"one", "two"},
		metadata.Description: {"unmapped"}, "orientation": {"S=r,T=d"},
	}
	plan, err := r.MapToFormat(fields, "iff", metadata.TransferOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Patch) != 2 || len(plan.Skipped) != 2 || plan.Skipped[0].Field != metadata.Authors || plan.Skipped[1].Field != metadata.Description {
		t.Fatalf("plan %+v", plan)
	}
	fields[metadata.Comments][1] = "changed"
	c, err := r.Capabilities("iff")
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Apply(nil, plan.Patch)
	if err != nil || !slices.Equal(got[metadata.Comments], []string{"one", "two"}) || !slices.Equal(got[metadata.Title], []string{""}) {
		t.Fatalf("mapped %v %v", got, err)
	}
	strict, err := r.MapToFormat(fields, "iff", metadata.TransferOptions{Strict: true})
	if err == nil || len(strict.Patch) != 0 || len(strict.Skipped) != 2 {
		t.Fatalf("strict plan %+v %v", strict, err)
	}
	only, err := r.MapToFormat(fields, "iff", metadata.TransferOptions{Fields: []metadata.Field{metadata.Comments}, Strict: true})
	if err != nil || len(only.Patch) != 1 || only.Patch[0].Field != metadata.Comments {
		t.Fatalf("selection %+v %v", only, err)
	}
	if _, err := r.MapToFormat(fields, "iff", metadata.TransferOptions{Fields: []metadata.Field{"orientation"}}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("technical transfer: %v", err)
	}
}
