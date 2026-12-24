//go:build js && wasm

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"strings"
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestConversionPolicies(t *testing.T) {
	registerFunctions()
	g := js.Global()
	open, export, convert := g.Get("picsetgoOpen"), g.Get("picsetgoExport"), g.Get("picsetgoConvert")
	defer g.Call("picsetgoClose")
	r, err := registry()
	if err != nil {
		t.Fatal(err)
	}
	var pixels, tagged, source bytes.Buffer
	if err := png.Encode(&pixels, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	fields := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"Möwe"}},
		{Op: metadata.Set, Field: metadata.CameraSerial, Values: []string{"serial"}},
		{Op: metadata.Set, Field: metadata.DPI, Values: []string{"300:150"}},
	}
	if err := r.Update(t.Context(), "png", &pixels, &tagged, fields); err != nil {
		t.Fatal(err)
	}
	profile := make([]byte, 132)
	profile[3], profile[8] = 132, 4
	copy(profile[12:], "mntrRGB XYZ ")
	copy(profile[36:], "acsp")
	if err := r.SetICCProfile(t.Context(), "png", &tagged, &source, profile); err != nil {
		t.Fatal(err)
	}
	input := jsBytes(source.Bytes())
	src := open.Invoke(input).Get("metadata")
	if !src.Get("normalized").Truthy() || src.Get("normalized").Get("fields").Get("title").Index(0).String() != "Möwe" {
		t.Fatal("missing normalized input fields")
	}
	for _, tc := range []struct {
		policy             string
		title, serial, icc bool
	}{
		{"preserve", true, true, true}, {"strict", true, true, true}, {"privacy", true, false, false},
		{"none", false, false, false}, {"technical", false, false, true}, {"copyright-only", false, false, false},
		{"descriptive", true, false, false}, {"custom", true, false, false},
	} {
		t.Run(tc.policy, func(t *testing.T) {
			opts := map[string]any{"policy": tc.policy}
			if tc.policy == "custom" {
				opts["fields"] = []any{"title"}
				opts["strict"] = true
			}
			got := export.Invoke("jpeg", 85, opts)
			b := binaryResult(t, got)
			m, err := r.Read(t.Context(), "jpeg", bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			summary := got.Get("outputMetadata")
			if !summary.Truthy() || !got.Get("transfer").Truthy() {
				t.Fatal("missing output inspection or transfer")
			}
			if (len(m.Fields[metadata.Title]) > 0) != tc.title || (len(m.Fields[metadata.CameraSerial]) > 0) != tc.serial || (m.Color != nil && bytes.Equal(m.Color.ICCProfile, profile)) != tc.icc {
				t.Fatalf("incorrect output fields %v", m.Fields)
			}
			if summary.Get("fields").Get("title").Truthy() != tc.title || summary.Get("fields").Get("cameraSerial").Truthy() != tc.serial || got.Get("transfer").Get("copyICC").Truthy() != tc.icc {
				t.Fatal("output summary does not match bytes")
			}
			if tc.policy == "privacy" && summary.Get("dpi").Get("x").Float() != 300 {
				t.Fatal("lost precise DPI")
			}
			if !summary.Get("iccProfile").IsUndefined() || !got.Get("transfer").Get("patch").IsUndefined() {
				t.Fatal("unnecessary payload")
			}
		})
	}
	strict := map[string]any{"policy": "strict"}
	bad := export.Invoke("gif", strict)
	if !bad.Get("error").Truthy() || !bad.Get("bytes").IsUndefined() || !bad.Get("transfer").Get("skipped").Truthy() {
		t.Fatal("missing strict diagnostics")
	}
	missing := export.Invoke("qoi", map[string]any{"policy": "preserve"})
	binaryResult(t, missing)
	if missing.Get("outputMetadata").Truthy() || !missing.Get("transfer").Get("warnings").Truthy() {
		t.Fatal("unreadable output reported as empty")
	}
	one := convert.Invoke(input, "png", js.Undefined(), map[string]any{"policy": "strict", "fields": []any{"title"}})
	binaryResult(t, one)
	if !one.Get("outputMetadata").Get("fields").Get("title").Truthy() || one.Get("transfer").Get("copyICC").Truthy() {
		t.Fatal("incorrect strict selection")
	}
	for _, invalid := range []any{
		nil, 42, "privacy", map[string]any{}, map[string]any{"policy": "custom"},
		map[string]any{"policy": "strict", "fields": "title"},
		map[string]any{"policy": "strict", "fields": []any{1}},
		map[string]any{"policy": "preserve", "strict": 1},
		map[string]any{"policy": "bogus"},
		map[string]any{"policy": "custom", "fields": []any{"unknown"}},
	} {
		v := export.Invoke("png", js.Undefined(), invalid)
		if !v.Get("error").Truthy() || !v.Get("bytes").IsUndefined() {
			t.Errorf("accepted %v", invalid)
		}
	}
	legacy := export.Invoke("jpeg", 85)
	binaryResult(t, legacy)
	if !legacy.Get("transfer").IsUndefined() || !legacy.Get("outputMetadata").IsUndefined() {
		t.Fatal("legacy call unexpectedly opted into transfer")
	}
	if !bytes.Equal(binaryResult(t, g.Call("picsetgoICC", "extract")), profile) {
		t.Fatal("source mutated")
	}
}

func TestOneShotPlaybackComparison(t *testing.T) {
	registerFunctions()
	input, err := os.ReadFile("../../testimgs/iff/anim5_opaque.iff")
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry()
	if err != nil {
		t.Fatal(err)
	}
	var tagged bytes.Buffer
	if err := r.Update(t.Context(), "iff", bytes.NewReader(input), &tagged, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Frame: new(1), Values: []string{"Second"}},
	}); err != nil {
		t.Fatal(err)
	}
	got := js.Global().Call("picsetgoConvert", jsBytes(tagged.Bytes()), "png", map[string]any{"policy": "preserve"})
	binaryResult(t, got)
	before := got.Get("metadata").Get("normalized")
	plan := got.Get("transfer")
	if before.Get("frameFields").Index(1).Get("title").Index(0).String() != "Second" ||
		before.Get("frameCount").Int() != 3 || got.Get("outputMetadata").Get("frameCount").Truthy() ||
		plan.Get("skipped").Index(0).Get("frame").Int() != 1 || !plan.Get("warnings").Truthy() {
		t.Fatal("frame-local field or animation loss missing from review")
	}
}

func TestConversionUnavailableSource(t *testing.T) {
	registerFunctions()
	input := jsBytes([]byte("farbfeld\x00\x00\x00\x01\x00\x00\x00\x01\xff\xff\x00\x00\x00\x00\xff\xff"))
	g := js.Global()
	got := g.Call("picsetgoConvert", input, "png", js.Undefined(), map[string]any{"policy": "preserve"})
	binaryResult(t, got)
	if !got.Get("transfer").Get("warnings").Truthy() {
		t.Fatal("missing source warning")
	}
	bad := g.Call("picsetgoConvert", input, "png", js.Undefined(), map[string]any{"policy": "strict"})
	if !strings.Contains(bad.Get("error").String(), "unavailable") || !bad.Get("bytes").IsUndefined() {
		t.Fatal("strict conversion needs a metadata reader")
	}
}

func TestPHMConversion(t *testing.T) {
	registerFunctions()
	input := jsBytes([]byte("Ph\n# Coast\n1 1\n-2\n\x00\x38"))
	got := js.Global().Call("picsetgoConvert", input, "png", map[string]any{"policy": "strict"})
	binaryResult(t, got)
	m := got.Get("metadata")
	if m.Get("format").String() != "phm" || m.Get("hdr").Get("sampleType").String() != "Half Float" || m.Get("hdr").Get("scaleFactor").Float() != 2 || got.Get("importReport").Get("source").Get("sampleBits").Int() != 16 || got.Get("outputMetadata").Get("fields").Get("comments").Index(0).String() != "Coast" {
		t.Fatal("missing PHM metadata or transfer", got)
	}
}
