package capabilities_test

import (
	"testing"

	"github.com/rabenauge/picsetgo/capabilities"
	_ "github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
	"github.com/rabenauge/picsetgo/metadata/png"
)

func TestRegistered(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(png.Adapter{}); err != nil {
		t.Fatal(err)
	}
	var last string
	for _, c := range capabilities.Registered(&r) {
		if c.Format <= last {
			t.Fatalf("format %q after %q", c.Format, last)
		}
		last = c.Format
		if c.Format == "iff" && (c.CanDecode || c.CanEncode || c.Metadata == nil) {
			t.Fatalf("expected metadata only: %+v", c)
		}
	}
	c, ok := capabilities.Lookup(" ILBM ", &r)
	if !ok || !c.CanDecode || !c.CanEncode || c.Metadata == nil || c.Metadata.Format != "iff" {
		t.Fatalf("shared adapter %+v", c)
	}
	if _, ok := capabilities.Lookup("iff", nil); ok {
		t.Fatal("metadata registry leaked into codec-only query")
	}
	c, ok = capabilities.Lookup("png", &r)
	if !ok || c.CanDecode || !c.CanEncode || !c.Metadata.CanWriteICC {
		t.Fatalf("expected built-in encoder and metadata: %+v", c)
	}
	delete(c.Metadata.Fields, metadata.Title)
	next, _ := capabilities.Lookup("png", &r)
	if !next.Metadata.Fields[metadata.Title].Set {
		t.Fatal("metadata snapshot mutated the registry")
	}
}

func TestIFFVariantCapabilities(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name            string
		frames, palette bool
	}{
		{"rgb8", false, false}, {"ilbm", false, true}, {"anim", true, true}, {"iff", true, true},
	} {
		f, ok := capabilities.Lookup(tc.name, &r)
		if !ok || f.Metadata == nil || f.Metadata.SupportsFrameMetadata != tc.frames || f.Metadata.Fields[metadata.FrameDuration].Set != tc.frames || (f.Metadata.NativeEdit == "palette") != tc.palette {
			t.Fatalf("%s: %+v", tc.name, f.Metadata)
		}
	}
}
