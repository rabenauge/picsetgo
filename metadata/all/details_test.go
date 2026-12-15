package all_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func checkDetails(t *testing.T, m *metadata.Metadata, want string) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]map[string]any
	var parts map[string]json.RawMessage
	if err = json.Unmarshal(b, &parts); err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	for section, fields := range expected {
		var values map[string]any
		if err = json.Unmarshal(parts[section], &values); err != nil {
			t.Fatalf("missing %s: %v", section, err)
		}
		for key, v := range fields {
			if !reflect.DeepEqual(values[key], v) {
				t.Errorf("%s.%s got %v want %v", section, key, values[key], v)
			}
		}
	}
}

func TestDescriptiveView(t *testing.T) {
	m := (&metadata.Metadata{Fields: metadata.Fields{"title": {"", "Two"}, "authors": {"A", "B"}, "rating": {"0"}, "modifiedAt": {"2026:05:01 12:00:00"}, "custom": {"artist=Alice", "artist=B", "note=a=b", "empty="}}}).WithDetails()
	m.Fields["authors"][0] = "changed"
	checkDetails(t, m, `{"descriptive":{"title":["","Two"],"authors":["A","B"],"rating":0,"modifiedAt":"2026:05:01 12:00:00","custom":{"artist":["Alice","B"],"note":["a=b"],"empty":[""]}}}`)
}

func TestCustomDescriptionRoundTrip(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"jpeg", "png", "webp", "tiff", "psd", "avif", "jpegxl", "jp2", "jpegxr"} {
		c, err := r.Capabilities(key)
		if err != nil || !c.SupportsCustomFields || !c.Fields["custom"].Add {
			t.Errorf("%s missing custom support", key)
		}
	}
	for _, value := range []string{"no-key", "=empty", "   =blank", "a\n=b"} {
		if err := r.Validate("jpeg", metadata.Patch{{Op: metadata.Set, Field: "custom", Values: []string{value}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("accepted %q: %v", value, err)
		}
	}
	var src, edited, target, out, safe, removed bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	if err = jpeg.Encode(&src, img, nil); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&target, img); err != nil {
		t.Fatal(err)
	}
	values := []string{"name=private", "name=Müller & <Zoë>", "url=a=b", "blank="}
	p := metadata.Patch{{Op: metadata.Set, Field: "custom", Values: values[:1]}, {Op: metadata.Add, Field: "custom", Values: values[1:]}, {Op: metadata.Set, Field: "modifiedAt", Values: []string{"2026:05:01 12:00:00"}}}
	if err = r.Update(t.Context(), "jpeg", &src, &edited, p); err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "jpeg", &edited)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := r.PlanConversion(m, &metadata.Metadata{Format: "png"}, metadata.ConversionOptions{Policy: metadata.PolicyDescriptive, Strict: true})
	if err != nil || len(plan.Patch) != 2 {
		t.Fatal(plan, err)
	}
	if err = r.Update(t.Context(), "png", &target, &out, plan.Patch); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "png", bytes.NewReader(out.Bytes()))
	if err != nil || !reflect.DeepEqual(m.Fields["custom"], values) {
		t.Fatal(m, err)
	}
	if err = r.Sanitize(t.Context(), "png", bytes.NewReader(out.Bytes()), &safe, metadata.RemovePersonalData); err != nil || bytes.Contains(safe.Bytes(), []byte("private")) {
		t.Fatal("custom leaked", err)
	}
	if err = r.Update(t.Context(), "png", &out, &removed, metadata.Patch{{Op: metadata.Remove, Field: "custom"}}); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "png", &removed)
	if err != nil || len(m.Fields) != 1 || len(m.Fields["modifiedAt"]) != 1 {
		t.Fatal(m, err)
	}
}

func TestPhysicalUnits(t *testing.T) {
	for _, tc := range []struct {
		f    metadata.Fields
		want string
	}{
		{metadata.Fields{"pixelAspectRatio": {"4:3"}}, `{"technical":{"pixelAspectRatio":1.3333333333333333,"dpi":null}}`},
		{metadata.Fields{"pixelsPerMeter": {"10000:5000"}}, `{"technical":{"pixelAspectRatio":0.5,"dpi":{"x":254,"y":127}}}`},
		{metadata.Fields{"resolutionUnit": {"3"}, "xResolution": {"100/1"}, "yResolution": {"200"}}, `{"technical":{"pixelAspectRatio":2,"dpi":{"x":254,"y":508}}}`},
		{metadata.Fields{"resolutionUnit": {"1"}, "xResolution": {"100"}, "yResolution": {"200"}}, `{"technical":{"pixelAspectRatio":2,"dpi":null}}`},
		{metadata.Fields{"xResolution": {"100"}}, `{"technical":{"pixelAspectRatio":null,"dpi":null}}`},
	} {
		checkDetails(t, (&metadata.Metadata{Fields: tc.f}).WithDetails(), tc.want)
	}
}

func TestRegistryDPI(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"jpeg", "png", "tiff", "webp"} {
		c, err := r.Capabilities(key)
		if err != nil || !c.Fields["dpi"].Set || !c.Fields["dpi"].Remove {
			t.Error(key, err)
		}
		for _, bad := range []string{"0", "1:0", "1:2:3", "-1", "NaN", "1e999"} {
			if err = r.Validate(key, metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{bad}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
				t.Errorf("%s %q: %v", key, bad, err)
			}
		}
	}
	for _, key := range []string{"jpeg", "png"} {
		var src, out, removed bytes.Buffer
		img := image.NewGray(image.Rect(0, 0, 2, 2))
		if key == "jpeg" {
			err = jpeg.Encode(&src, img, nil)
		} else {
			err = png.Encode(&src, img)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err = r.Update(t.Context(), key, &src, &out, metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{"254:127"}}}); err != nil {
			t.Fatal(err)
		}
		m, err := r.Read(t.Context(), key, bytes.NewReader(out.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		checkDetails(t, m, `{"technical":{"dpi":{"x":254,"y":127},"pixelAspectRatio":0.5}}`)
		if key == "png" && !reflect.DeepEqual(m.Fields["pixelsPerMeter"], []string{"10000:5000"}) {
			t.Fatal(m.Fields)
		}
		if err = r.Update(t.Context(), key, &out, &removed, metadata.Patch{{Op: metadata.Remove, Field: "dpi"}}); err != nil {
			t.Fatal(err)
		}
		m, err = r.Read(t.Context(), key, &removed)
		if err != nil {
			t.Fatal(err)
		}
		checkDetails(t, m, `{"technical":{"dpi":null}}`)
	}
}

func TestCopyDensityAcrossRepresentations(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		src    metadata.Fields
		target string
		want   metadata.Field
		value  string
	}{
		{metadata.Fields{"pixelsPerMeter": {"10000:5000"}}, "jpeg", "dpi", "254:127"},
		{metadata.Fields{"xResolution": {"300"}, "yResolution": {"150"}, "resolutionUnit": {"2"}}, "png", "dpi", "300:150"},
	} {
		plan, err := r.MapToFormat(tc.src, tc.target, metadata.TransferOptions{Fields: []metadata.Field{"dpi"}, Strict: true})
		if err != nil || len(plan.Patch) != 1 || plan.Patch[0].Field != tc.want || plan.Patch[0].Values[0] != tc.value {
			t.Fatal(plan, err)
		}
		plan, err = r.MapToFormat(tc.src, tc.target, metadata.TransferOptions{All: true, Strict: true})
		if err != nil || len(plan.Patch) == 0 {
			t.Fatal(plan, err)
		}
	}
}

func TestDensitySelectionAndGammaPolicy(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "png", Fields: metadata.Fields{"pixelsPerMeter": {"10000:5000"}, "gamma": {"0.45455"}, "custom": {"secret=test"}}}
	for _, policy := range []metadata.Policy{metadata.PolicyPrivacy, metadata.PolicyTechnical} {
		plan, err := r.PlanConversion(src, &metadata.Metadata{Format: "jpeg"}, metadata.ConversionOptions{Policy: policy})
		if err != nil || len(plan.Patch) != 1 || plan.Patch[0].Field != "dpi" {
			t.Error(policy, plan, err)
		}
		if policy == metadata.PolicyTechnical && (len(plan.Skipped) != 1 || plan.Skipped[0].Field != "gamma") {
			t.Error("gamma should be left to the encoder", plan)
		}
	}
	c, _ := r.Capabilities("png")
	if !c.Fields["dpi"].Read {
		t.Error("missing read capability")
	}
	if err = c.Validate(metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{"invalid"}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Error("bad DPI", err)
	}
	f, err := c.Apply(nil, metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{"254"}}})
	if err != nil || !reflect.DeepEqual(f["pixelsPerMeter"], []string{"10000:10000"}) || len(f["dpi"]) != 0 {
		t.Error(f, err)
	}
}

func TestPhysicalSelectionDoesNotMixSources(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// An explicitly selected EXIF resolution must not be replaced by an
	// unselected, conflicting pHYs value.
	fields := metadata.Fields{"pixelsPerMeter": {"10000:5000"}, "xResolution": {"72"}, "yResolution": {"72"}, "resolutionUnit": {"2"}}
	plan, err := r.MapToFormat(fields, "png", metadata.TransferOptions{Fields: []metadata.Field{"xResolution", "yResolution", "resolutionUnit"}, Strict: true})
	if err != nil || len(plan.Patch) != 1 || plan.Patch[0].Values[0] != "72:72" {
		t.Fatal(plan, err)
	}
	plan, err = r.MapToFormat(fields, "jpeg", metadata.TransferOptions{All: true, Strict: true})
	if err == nil || len(plan.Skipped) == 0 || len(plan.Patch) > 0 {
		t.Fatal("silent density conflict", plan, err)
	}
}

func TestPhotoSettingsAndLocation(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for f, v := range map[metadata.Field]string{
		"whiteBalance": "2", "exposureProgram": "10", "meteringMode": "7", "focalLength35mm": "0",
		"focusDistance": "-1", "exposureCompensation": "-1/0", "focalPlaneResolutionUnit": "6", "focalPlaneXResolution": "0",
	} {
		if err := r.Validate("jpeg", metadata.Patch{{Op: metadata.Set, Field: f, Values: []string{v}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("%s=%s: %v", f, v, err)
		}
	}
	var src, edited, safe, cleared bytes.Buffer
	if err := jpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 3, 2)), nil); err != nil {
		t.Fatal(err)
	}
	values := metadata.Fields{
		"whiteBalance": {"0"}, "exposureProgram": {"3"}, "meteringMode": {"255"}, "flash": {"25"},
		"focalLength35mm": {"75"}, "focalLength": {"50"}, "focusDistance": {"3/2"}, "exposureCompensation": {"-1/3"},
		"focalPlaneXResolution": {"4000"}, "focalPlaneYResolution": {"4001"}, "focalPlaneResolutionUnit": {"2"},
		"country": {"Deutschland"}, "region": {"Bayern"}, "city": {"München"}, "locationDescription": {"Marienplatz"}, "imageID": {"ID42"},
	}
	var set, remove metadata.Patch
	for f, v := range values {
		set = append(set, metadata.Change{Op: metadata.Set, Field: f, Values: v})
		remove = append(remove, metadata.Change{Op: metadata.Remove, Field: f})
	}
	if err := r.Update(t.Context(), "jpeg", bytes.NewReader(src.Bytes()), &edited, set); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(edited.Bytes(), []byte("ExposureBiasValue")) || !bytes.Contains(edited.Bytes(), []byte("FocalLengthIn35mmFilm")) {
		t.Fatal("missing XMP properties")
	}
	m, err := r.Read(t.Context(), "jpeg", bytes.NewReader(edited.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	checkDetails(t, m, `{"camera":{"whiteBalance":0,"exposureProgram":3,"meteringMode":255,"flashMode":3,"flashFired":true,"focalLength35mm":75,"focalLength":50,"focusDistance":1.5,"exposureCompensation":-0.3333333333333333,"focalPlaneXResolution":4000,"focalPlaneYResolution":4001,"focalPlaneResolutionUnit":2,"captureID":"ID42"},"location":{"country":"Deutschland","region":"Bayern","city":"München","description":"Marienplatz"}}`)
	plan, err := r.PlanConversion(m, &metadata.Metadata{Format: "png"}, metadata.ConversionOptions{Policy: metadata.PolicyTechnical, Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	var target, converted bytes.Buffer
	if err := png.Encode(&target, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	if err := r.Update(t.Context(), "png", &target, &converted, plan.Patch); err != nil {
		t.Fatal(err)
	}
	copy, err := r.Read(t.Context(), "png", &converted)
	if err != nil {
		t.Fatal(err)
	}
	if copy.Location != nil || copy.Camera == nil || copy.Camera.CaptureID != "" {
		t.Fatal("technical conversion leaked place or ID")
	}
	for _, f := range []metadata.Field{"flash", "focalLength", "focalLength35mm", "focusDistance", "whiteBalance", "exposureProgram", "meteringMode", "exposureCompensation", "focalPlaneXResolution", "focalPlaneYResolution", "focalPlaneResolutionUnit"} {
		if !reflect.DeepEqual(copy.Fields[f], m.Fields[f]) {
			t.Errorf("%s changed on conversion: %v", f, copy.Fields[f])
		}
	}
	if err := r.Sanitize(t.Context(), "jpeg", bytes.NewReader(edited.Bytes()), &safe, metadata.RemoveGPS); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(safe.Bytes(), []byte("Marienplatz")) || bytes.Contains(safe.Bytes(), []byte("Bayern")) || !bytes.Contains(safe.Bytes(), []byte("ExposureBiasValue")) {
		t.Fatal("location sanitization")
	}
	if err := r.Update(t.Context(), "jpeg", &edited, &cleared, remove); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "jpeg", &cleared)
	if err != nil || len(m.Fields) != 0 || m.Camera != nil {
		t.Fatal(m, err)
	}
}
