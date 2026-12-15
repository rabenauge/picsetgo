package all_test

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestCapabilityQueries(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	keys := r.Formats()
	if !slices.IsSorted(keys) || !slices.Contains(keys, "jpeg") {
		t.Fatal(keys)
	}
	for _, key := range keys {
		c, err := r.Capabilities(key)
		if err != nil || c.SupportedFields == nil || len(c.SupportedStandards) == 0 || len(c.SupportedFields) != len(c.Fields) || !slices.IsSorted(c.SupportedFields) {
			t.Fatal(key, c, err)
		}
		var write, add, remove, multi bool
		for _, f := range c.SupportedFields {
			v := c.Fields[f]
			write = write || v.Set
			add = add || v.Add
			remove = remove || v.Remove
			multi = multi || v.Multiple
			if _, ok := c.FieldConstraints[f]; !ok {
				t.Errorf("%s %s lacks constraints", key, f)
			}
		}
		if c.CanWrite != write || c.CanAdd != add || c.CanRemove != remove || c.SupportsMultipleValues != multi {
			t.Fatal(key, c)
		}
	}
	c, _ := r.Capabilities("jpeg")
	if !c.SupportsUnicode || !c.SupportsRawMetadata || !c.Fields[metadata.GPSLatitude].Set || !slices.Contains(c.SupportedStandards, "EXIF") {
		t.Fatal(c)
	}
	c.SupportedStandards[0] = "wrong"
	c.SupportedFields[0] = "wrong"
	delete(c.FieldConstraints, metadata.GPSLatitude)
	d, _ := r.Capabilities("jpeg")
	if d.SupportedStandards[0] == "wrong" || d.SupportedFields[0] == "wrong" || d.FieldConstraints[metadata.GPSLatitude].Type == "" {
		t.Fatal("shared capabilities")
	}
	iff, _ := r.Capabilities("iff")
	if iff.SupportsUnicode || !iff.SupportsFrameMetadata || iff.FieldConstraints[metadata.Title].MaxBytes != 255 {
		t.Fatal(iff)
	}
	ktx, _ := r.Capabilities("ktx2")
	if !ktx.SupportsCustomFields {
		t.Fatal(ktx)
	}
	raw, _ := r.Capabilities("cameraraw")
	if raw.CanWrite || !raw.Fields[metadata.ISO].Read {
		t.Fatal(raw)
	}
	dds, _ := r.Capabilities("dds")
	if len(dds.FieldConstraints["alphaMode"].AllowedValues) != 5 {
		t.Fatal(dds)
	}
}

func TestExtendedPhotoAndRights(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	fields := metadata.Fields{
		metadata.CameraMake: {"Camera maker"}, metadata.CameraModel: {"Model A"}, metadata.CameraSerial: {"body-secret"},
		metadata.LensMake: {"Lens maker"}, metadata.LensModel: {"50 mm"}, metadata.LensSerial: {"lens-secret"},
		metadata.FocalLength: {"50"}, metadata.ISO: {"400"}, metadata.FNumber: {"2.8"}, metadata.ExposureTime: {"1/125"}, metadata.Flash: {"1"},
		metadata.DateTimeOriginal: {"2026:09:03 12:34:56"}, metadata.OffsetTimeOriginal: {"+02:00"}, metadata.ModifiedAt: {"2026:09:04 15:30:25"},
		metadata.GPSLatitude: {"-33.875"}, metadata.GPSLongitude: {"151.25"}, metadata.GPSAltitude: {"-7.5"}, metadata.GPSDirection: {"270.5"}, metadata.GPSDirectionRef: {"M"},
		metadata.Orientation: {"6"}, metadata.ColorSpace: {"1"}, metadata.XResolution: {"300"}, metadata.YResolution: {"300"}, metadata.ResolutionUnit: {"2"},
		metadata.RightsHolder: {"Ada", "Bodo"}, metadata.License: {"https://example.org/license"}, metadata.RightsUsageTerms: {"Nur privat – test"}, metadata.LicenseURL: {"https://example.net/?a=1&b=2"},
	}
	var edits, remove metadata.Patch
	for f, v := range fields {
		edits = append(edits, metadata.Change{Op: metadata.Set, Field: f, Values: v})
		remove = append(remove, metadata.Change{Op: metadata.Remove, Field: f})
	}
	for _, format := range []string{"jpeg", "png"} {
		t.Run(format, func(t *testing.T) {
			var orig, edited, clean, empty bytes.Buffer
			img := image.NewGray(image.Rect(0, 0, 9, 7))
			if format == "jpeg" {
				err = jpeg.Encode(&orig, img, nil)
			} else {
				err = png.Encode(&orig, img)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = r.Update(t.Context(), format, bytes.NewReader(orig.Bytes()), &edited, edits); err != nil {
				t.Fatal(err)
			}
			m, err := r.Read(t.Context(), format, bytes.NewReader(edited.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			for f, v := range fields {
				if !slices.Equal(m.Fields[f], v) {
					t.Errorf("%s %v want %v", f, m.Fields[f], v)
				}
			}
			if m.Camera == nil || m.Camera.SerialNumber != "body-secret" || m.Camera.ISO != 400 || m.Camera.ExposureTime == nil || *m.Camera.ExposureTime != 0.008 || m.GPS == nil || *m.GPS.Latitude != -33.875 || m.Technical == nil || m.Technical.Orientation != 6 || m.Rights == nil || len(m.Rights.Holders) != 2 {
				t.Fatalf("missing typed details: %+v", m)
			}
			if err = r.Sanitize(t.Context(), format, bytes.NewReader(edited.Bytes()), &clean, metadata.RemovePersonalData); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(clean.Bytes(), []byte("secret")) {
				t.Fatal("serial survived")
			}
			safe, err := r.Read(t.Context(), format, &clean)
			if err != nil || safe.GPS != nil || len(safe.Fields[metadata.RightsHolder]) != 0 {
				t.Fatal(safe, err)
			}
			if err = r.Update(t.Context(), format, bytes.NewReader(edited.Bytes()), &empty, remove); err != nil {
				t.Fatal(err)
			}
			m, err = r.Read(t.Context(), format, &empty)
			if err != nil || len(m.Fields) > 0 {
				t.Fatal(m, err)
			}
		})
	}
	for f, v := range map[metadata.Field]string{metadata.GPSLatitude: "91", metadata.GPSLongitude: "NaN", metadata.GPSDirection: "360", metadata.Orientation: "9", metadata.FNumber: "-1", metadata.OffsetTimeOriginal: "+99:99", metadata.DateTimeOriginal: "2025:02:29 00:00:00", metadata.ExposureTime: "1/0", metadata.ISO: "-1", metadata.Flash: "128"} {
		if err := r.Validate("jpeg", metadata.Patch{{Op: metadata.Set, Field: f, Values: []string{v}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("%s accepted %s: %v", f, v, err)
		}
	}
}

func TestPhotoPolicies(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "jpeg", Fields: metadata.Fields{
		metadata.CameraSerial: {"private"}, metadata.Copyright: {"notice"}, metadata.RightsHolder: {"Ada"}, metadata.GPSLatitude: {"0"}, metadata.ISO: {"1600"},
	}}
	for policy, want := range map[metadata.Policy][]metadata.Field{
		metadata.PolicyPreserve:      {metadata.CameraSerial, metadata.Copyright, metadata.GPSLatitude, metadata.ISO, metadata.RightsHolder},
		metadata.PolicyPrivacy:       {metadata.Copyright},
		metadata.PolicyCopyrightOnly: {metadata.Copyright},
		metadata.PolicyTechnical:     {metadata.ISO},
		metadata.PolicyDescriptive:   {metadata.Copyright, metadata.RightsHolder},
		metadata.PolicyCustom:        {metadata.GPSLatitude},
	} {
		opt := metadata.ConversionOptions{Policy: policy, Strict: true}
		if policy == metadata.PolicyCustom {
			opt.Fields = want
		}
		plan, err := r.PlanConversion(src, &metadata.Metadata{Format: "png"}, opt)
		var got []metadata.Field
		for _, c := range plan.Patch {
			got = append(got, c.Field)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(policy, got, err)
		}
	}
}
