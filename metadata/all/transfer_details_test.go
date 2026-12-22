package all_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"reflect"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestCopyPhotoBetweenFormats(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	fields := metadata.Fields{"gpsLongitude": {"-13.25"}, "cameraSerial": {"a"}, "license": {"https://example.org"}, "rightsHolder": {"Ada", "Jean"}, "iso": {"100"}}
	choose := []metadata.Field{"gpsLongitude", "cameraSerial", "license", "rightsHolder", "iso"}
	plan, err := r.MapToFormat(fields, "png", metadata.TransferOptions{Fields: choose, Strict: true})
	if err != nil || len(plan.Patch) != 5 {
		t.Fatal(plan, err)
	}
	fields["iso"][0] = "200"
	if _, err = r.MapToFormat(fields, "iff", metadata.TransferOptions{Fields: choose, Strict: true}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
	var dst, out bytes.Buffer
	if err = png.Encode(&dst, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err = r.Update(t.Context(), "png", &dst, &out, plan.Patch); err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "png", &out)
	if err != nil || m.Camera.ISO != 100 || *m.GPS.Longitude != -13.25 || !slices.Equal(m.Rights.Holders, []string{"Ada", "Jean"}) {
		t.Fatal(m, err)
	}
}

func TestDescribePhotoRoundTrip(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	expected := metadata.Fields{
		"rating": {"4.5"}, "label": {"green"}, "category": {"Nature", "Water"}, "language": {"de-DE", "en"}, "contact": {"author@example.org"}, "website": {"https://example.org"}, "source": {"Archive"}, "credit": {"Photo agency"}, "contributor": {"Ada", "Jean"}, "publisher": {"Press"}, "subtitle": {"Küste"}, "copyrightYear": {"2026"}, "organization": {"Studio"}, "projectName": {"Sea"}, "documentID": {"uuid:123"}, "imageID": {"ID42"}, "createdAt": {"2025-01-02T03:04:05Z"}, "digitizedAt": {"2025-01-02T03:04:05+01:00"}, "softwareVersion": {"1.0"}, "creator": {"Creator"}, "subject": {"Ocean"},
	}
	var edits, remove metadata.Patch
	for f, vs := range expected {
		edits = append(edits, metadata.Change{Field: f, Op: metadata.Set, Values: vs})
		remove = append(remove, metadata.Change{Field: f, Op: metadata.Remove})
	}
	var src, jpg, dst, out, clean bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	if err = jpeg.Encode(&src, img, nil); err != nil {
		t.Fatal(err)
	}
	if err = r.Update(t.Context(), "jpeg", &src, &jpg, edits); err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "jpeg", &jpg)
	if err != nil || !reflect.DeepEqual(m.Fields, expected) {
		t.Fatal(m, err)
	}
	plan, err := r.PlanConversion(m, &metadata.Metadata{Format: "png"}, metadata.ConversionOptions{Policy: metadata.PolicyDescriptive, Strict: true})
	if err != nil || len(plan.Patch) != len(expected) {
		t.Fatal(plan, err)
	}
	if err = png.Encode(&dst, img); err != nil {
		t.Fatal(err)
	}
	if err = r.Update(t.Context(), "png", &dst, &out, plan.Patch); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "png", bytes.NewReader(out.Bytes()))
	if err != nil || !reflect.DeepEqual(m.Fields, expected) {
		t.Fatal(m, err)
	}
	if err = r.Sanitize(t.Context(), "png", bytes.NewReader(out.Bytes()), &clean, metadata.RemovePersonalData); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"author@example.org", "Photo agency", "uuid:123", "Studio", "ID42", "https://example.org"} {
		if bytes.Contains(clean.Bytes(), []byte(s)) {
			t.Error("survived privacy cleanup", s)
		}
	}
	clean.Reset()
	if err = r.Update(t.Context(), "png", &out, &clean, remove); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "png", &clean)
	if err != nil || len(m.Fields) > 0 {
		t.Fatal(m, err)
	}
}
func TestDescriptionValidation(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for f, bad := range map[metadata.Field][]string{"rating": {"-0.1", "5.01", "NaN", "1/2"}, "copyrightYear": {"-001", "123", "text"}, "language": {"de DE", "de-", "-DE"}, "createdAt": {"2025-02-29T05:34:10Z"}} {
		for _, v := range bad {
			if err := r.Validate("jpeg", metadata.Patch{{Field: f, Op: metadata.Set, Values: []string{v}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
				t.Errorf("%s %q: %v", f, v, err)
			}
		}
	}
}

func TestTechnicalHeaderJSON(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var gray, alpha, indexed bytes.Buffer
	if err = jpeg.Encode(&gray, image.NewGray(image.Rect(0, 0, 4, 2)), nil); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&alpha, image.NewNRGBA64(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&indexed, image.NewPaletted(image.Rect(0, 0, 4, 2), color.Palette{color.Black, color.White})); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key      string
		b        *bytes.Buffer
		expected string
	}{
		{"jpeg", &gray, `{"mimeType":"image/jpeg","channelCount":1,"bitDepth":8,"bitsPerPixel":8,"colorModel":"Gray","hasAlpha":false,"lossless":false,"compression":"JPEG"}`},
		{"png", &alpha, `{"mimeType":"image/png","channelCount":4,"bitDepth":16,"bitsPerPixel":64,"colorModel":"RGBA","hasAlpha":true,"lossless":true,"interlaced":false,"compression":"DEFLATE"}`},
		{"png", &indexed, `{"mimeType":"image/png","bitDepth":1,"bitsPerPixel":1,"paletteSize":2,"colorModel":"Indexed","hasAlpha":false}`},
	} {
		m, err := r.Read(t.Context(), tc.key, bytes.NewReader(tc.b.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		b, _ := json.Marshal(m.Technical)
		if json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(tc.expected), &want) != nil {
			t.Fatal(string(b))
		}
		want["fileSize"] = float64(tc.b.Len())
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s %s: %v want %v", tc.key, k, got[k], v)
			}
		}
	}
}

func TestTechnicalFixtureHeaders(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, path, expect string }{
		{"tiff", "../tiff/testdata/classic-le.tif", `{"mimeType":"image/tiff","colorModel":"Gray","byteOrder":"little","bitDepth":8,"compression":"DEFLATE","lossless":true}`},
		{"tiff", "../tiff/testdata/big-be.tif", `{"byteOrder":"big","bitDepth":8,"compression":"DEFLATE"}`},
		{"gif", "../../testimgs/gif/BYTELOCK.GIF", `{"mimeType":"image/gif","compression":"LZW","colorModel":"Indexed"}`},
		{"openexr", "../../testimgs/openexr/grad_half_zip.exr", `{"mimeType":"image/x-exr","compression":"ZIP","bitDepth":16}`},
		{"psd", "../../testimgs/psd/swatches.psd", `{"mimeType":"image/vnd.adobe.photoshop","byteOrder":"big","lossless":true}`},
		{"j2k", "../../testimgs/jpeg2000/gray16.j2k", `{"mimeType":"image/j2c","compression":"JPEG 2000","bitDepth":16,"channelCount":1}`},
		{"jp2", "../../testimgs/jpeg2000/rgba.jp2", `{"mimeType":"image/jp2","channelCount":4}`},
		{"iff", "../../testimgs/iff/24.iff", `{"mimeType":"image/x-ilbm","bitsPerPixel":24,"byteOrder":"big"}`},
	} {
		t.Run(tc.key, func(t *testing.T) {
			m, err := r.ReadFile(t.Context(), tc.key, tc.path)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(m.Technical)
			var got, want map[string]any
			if json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(tc.expect), &want) != nil {
				t.Fatal(string(b))
			}
			if got["fileSize"] == nil {
				t.Error("no file size")
			}
			for k, v := range want {
				if got[k] != v {
					t.Errorf("%s got %v want %v", k, got[k], v)
				}
			}
		})
	}
}

func TestEditorialConversionSkipsSourceFormat(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	src := &metadata.Metadata{Format: "jpeg", Fields: metadata.Fields{
		metadata.DCFormat: {"image/jpeg"}, metadata.CountryCode: {"DEU"}, metadata.CaptionWriter: {"Ada"}, metadata.Instructions: {"Credit"},
	}}
	plan, err := r.PlanConversion(src, &metadata.Metadata{Format: "png"}, metadata.ConversionOptions{Policy: metadata.PolicyPreserve})
	if err != nil || len(plan.Patch) != 3 || len(plan.Skipped) != 1 || plan.Skipped[0].Field != metadata.DCFormat {
		t.Fatal(plan, err)
	}
}
