package all_test

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/heif"
	"github.com/rabenauge/picsetgo/metadata/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata/jpegxl"
)

func TestUserCommentAcrossFormats(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, path string
		exif      metadata.CapabilityProvider
	}{
		{"avif", "../../internal/heif/testdata/opaque.avif", heif.Adapter{Format: "avif", NewFieldStandard: "EXIF"}},
		{"jp2", "../../testimgs/jpeg2000/rgba.jp2", jpeg2000.Adapter{NewFieldStandard: "EXIF"}},
		{"jpegxl", "../../formats/jpegxl/testdata/rgba8.jxl", jpegxl.Adapter{NewFieldStandard: "EXIF"}},
		{"jpegxr", "../../formats/jpegxr/testdata/gray-spatial.wdp", nil},
		{"psd", "../../testimgs/psd/swatches.psd", nil},
		{"tiff", "../tiff/testdata/classic-le.tif", nil},
	} {
		t.Run(tc.key, func(t *testing.T) {
			src, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			var native metadata.Registry
			for _, standard := range []string{"XMP", "EXIF"} {
				writer := r
				if standard == "EXIF" {
					if tc.exif == nil {
						continue
					}
					if err = native.Register(tc.exif); err != nil {
						t.Fatal(err)
					}
					writer = &native
				}
				p := metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"private-comment"}}, {Field: metadata.LicenseURL, Op: metadata.Set, Values: []string{"https://example.net/rights"}}}
				var edited, clean bytes.Buffer
				if err = writer.Update(t.Context(), tc.key, bytes.NewReader(src), &edited, p); err != nil {
					t.Fatal(standard, err)
				}
				m, err := r.Read(t.Context(), tc.key, bytes.NewReader(edited.Bytes()))
				if err != nil {
					t.Fatal(err)
				}
				if s := m.SourcesFor(metadata.Comments); len(s) != 1 || !s[0].Selected || s[0].Standard != standard || !slices.Equal(s[0].Values, p[0].Values) {
					t.Fatal(standard, s)
				}
				if err = r.Sanitize(t.Context(), tc.key, &edited, &clean, metadata.RemoveComments); err != nil {
					t.Fatal(standard, err)
				}
				if bytes.Contains(clean.Bytes(), []byte("private-comment")) {
					t.Fatal("comment survived cleanup")
				}
				m, err = r.Read(t.Context(), tc.key, &clean)
				if err != nil || len(m.SourcesFor(metadata.Comments)) != 0 || !slices.Equal(m.Fields[metadata.LicenseURL], p[1].Values) {
					t.Fatal(standard, m, err)
				}
			}
		})
	}
}
