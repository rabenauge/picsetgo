package metadata_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func caps() metadata.Capabilities {
	return metadata.Capabilities{Format: "fixture", CanRead: true, CanRewriteLosslessly: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Title:   {Set: true, Remove: true},
			metadata.Authors: {Set: true, Add: true, Multiple: true},
		}}
}

func TestPatchPreservesEmptyAbsentAndInput(t *testing.T) {
	old := metadata.Fields{metadata.Authors: {"one"}, metadata.Copyright: {"keep"}}
	patch := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{""}},
		{Op: metadata.Add, Field: metadata.Authors, Values: []string{"two"}},
	}
	got, err := caps().Apply(old, patch)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got[metadata.Title], []string{""}) || !slices.Equal(got[metadata.Authors], []string{"one", "two"}) {
		t.Fatal(got)
	}
	got[metadata.Copyright][0] = "changed"
	if old[metadata.Copyright][0] != "keep" || len(old[metadata.Authors]) != 1 {
		t.Fatal(old)
	}
	got, err = caps().Apply(got, metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
	if err != nil {
		t.Fatal(err)
	}
	if _, present := got[metadata.Title]; present {
		t.Fatal("title still present")
	}
}

type fixture struct{}

func (fixture) Capabilities() metadata.Capabilities { return caps() }
func (fixture) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	b, err := io.ReadAll(r)
	return &metadata.Metadata{Format: "fixture", Fields: metadata.Fields{metadata.Title: {string(b)}}}, err
}
func (fixture) Rewrite(ctx context.Context, r io.Reader, w io.Writer, p metadata.Patch) error {
	_, err := io.Copy(w, r)
	return err
}

func TestRegistryValidatesBeforeWriting(t *testing.T) {
	var reg metadata.Registry
	if err := reg.Register(fixture{}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(fixture{}); err == nil {
		t.Fatal("duplicate format accepted")
	}
	c, err := reg.Capabilities("fixture")
	if err != nil {
		t.Fatal(err)
	}
	delete(c.Fields, metadata.Title)
	result, err := reg.Read(t.Context(), "fixture", strings.NewReader("input"))
	if err != nil || result.Fields[metadata.Title][0] != "input" {
		t.Fatal(result, err)
	}

	for _, tc := range []struct {
		change metadata.Change
		want   error
	}{
		{metadata.Change{Op: metadata.Set, Field: metadata.Title}, metadata.ErrInvalidPatch},
		{metadata.Change{Op: metadata.Set, Field: metadata.Title, Values: []string{"a", "b"}}, metadata.ErrInvalidPatch},
		{metadata.Change{Op: metadata.Remove, Field: metadata.Title, Values: []string{"x"}}, metadata.ErrInvalidPatch},
		{metadata.Change{Op: metadata.Add, Field: metadata.Title, Values: []string{"x"}}, metadata.ErrUnsupported},
		{metadata.Change{Op: metadata.Set, Field: "width", Values: []string{"1"}}, metadata.ErrUnsupported},
		{metadata.Change{Op: metadata.Set, Field: metadata.Title, Values: []string{"\xff"}}, metadata.ErrInvalidPatch},
	} {
		var out bytes.Buffer
		err := reg.Update(t.Context(), "fixture", strings.NewReader("data"), &out, metadata.Patch{
			{Op: metadata.Set, Field: metadata.Title, Values: []string{"ok"}}, tc.change,
		})
		if !errors.Is(err, tc.want) || out.Len() != 0 {
			t.Errorf("%+v: %v, output %q", tc.change, err, out.String())
		}
	}
	var out bytes.Buffer
	err = reg.Update(t.Context(), "fixture", strings.NewReader("original"), &out, nil)
	if err != nil || out.String() != "original" {
		t.Fatal(out.String(), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reg.Read(ctx, "fixture", strings.NewReader("")); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := reg.Capabilities("unknown"); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}

type readOnly struct{ metadata.Reader }

func (readOnly) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "read-only", CanRead: true}
}

type restricted struct{ fixture }

func (restricted) ValidatePatch(p metadata.Patch) error {
	for _, change := range p {
		for _, v := range change.Values {
			if len(v) > 3 {
				return metadata.ErrInvalidPatch
			}
		}
	}
	return nil
}

func TestRegistryUsesAdapterConstraints(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(restricted{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(readOnly{fixture{}}); err != nil {
		t.Fatal(err)
	}
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"long"}}}
	for format, want := range map[string]error{"fixture": metadata.ErrInvalidPatch, "read-only": metadata.ErrUnsupported} {
		var output bytes.Buffer
		if err := r.Validate(format, patch); !errors.Is(err, want) {
			t.Errorf("Validate(%s): %v", format, err)
		}
		if err := r.Update(t.Context(), format, strings.NewReader("source"), &output, patch); !errors.Is(err, want) || output.Len() != 0 {
			t.Errorf("Update(%s): %v, output %q", format, err, output.Bytes())
		}
	}
}
