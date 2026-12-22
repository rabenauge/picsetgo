package picsetgo_test

import (
	"image"
	"os"
	"strings"
	"testing"

	p "github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
)

func reportFixture(t *testing.T, data []byte) p.ImportReport {
	t.Helper()
	img, err := p.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return img.ImportReport(data)
}

func TestImportReportFloat(t *testing.T) {
	for _, tc := range []struct {
		path   string
		status p.ImportStatus
		bits   int
		float  bool
	}{
		{"netpbm/rgb-be.pfm", p.ImportLimited, 8, false},
		{"openexr/grad_float_piz.exr", p.ImportNoIssue, 32, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			data, err := os.ReadFile("testimgs/" + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			r := reportFixture(t, data)
			if r.Status != tc.status || r.Source.SampleType != metadata.SampleFloat || r.Source.SampleBits != 32 || r.Decoded.Float != tc.float || r.Decoded.SampleBits != tc.bits {
				t.Fatalf("%+v %+v", r.Source, r)
			}
			if !tc.float && (len(r.Findings) != 1 || r.Findings[0].Code != "float_to_integer" || !strings.Contains(r.String(), "8-bit")) {
				t.Fatal(r)
			}
		})
	}
}

func TestImportReportPreview(t *testing.T) {
	data := testfixture.ReadGzip(t, "testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	r := reportFixture(t, data)
	if r.Status != p.ImportLimited || r.Decoded.Width != 570 || len(r.Findings) != 1 || r.Findings[0].Code != "embedded_preview" {
		t.Fatal(r)
	}
}

func TestImportReportAnimationRecovery(t *testing.T) {
	for _, tc := range []struct {
		name            string
		frames, decoded int
		status          p.ImportStatus
	}{
		{"disposal-transparent", 4, 4, p.ImportNoIssue},
		{"trailing-second-frame", 2, 1, p.ImportLimited},
	} {
		data, err := os.ReadFile("testimgs/gif/" + tc.name + ".gif")
		if err != nil {
			t.Fatal(err)
		}
		r := reportFixture(t, data)
		if r.Status != tc.status || r.Source.Frames != tc.frames || r.Decoded.Frames != tc.decoded {
			t.Fatalf("%s: %+v %+v %v", tc.name, r.Source, r.Decoded, r)
		}
	}
}

func TestAnalyzeImportPrecision(t *testing.T) {
	img := &p.Image{Format: "png", Image: image.NewGray(image.Rect(0, 0, 2, 3))}
	m := &metadata.Metadata{Format: "png", Width: 2, Height: 3, Technical: &metadata.TechnicalMetadata{BitDepth: 16, HasAlpha: new(true)}}
	r := p.AnalyzeImport(img, p.ImportSource{Metadata: m})
	if r.Status != p.ImportLimited || len(r.Findings) != 2 || r.Findings[0].Code != "bit_depth" || r.Findings[1].Code != "alpha_channel" {
		t.Fatal(r)
	}
	m.Technical = &metadata.TechnicalMetadata{BitDepth: 8}
	img.Image = image.NewNRGBA(image.Rect(0, 0, 3, 2))
	m.Technical.HasAlpha = new(true)
	r = p.AnalyzeImport(img, p.ImportSource{Metadata: m})
	if r.Status != p.ImportNoIssue || len(r.Findings) != 0 {
		t.Fatal(r)
	}
	img.Image = image.NewGray(image.Rect(0, 0, 1, 1))
	r = p.AnalyzeImport(img, p.ImportSource{Metadata: m})
	if r.Status != p.ImportLimited || r.Findings[0].Code != "dimensions" {
		t.Fatal(r)
	}
}

func TestImportReportUnknown(t *testing.T) {
	img := &p.Image{Format: "custom", Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	other := &metadata.Metadata{Format: "png", Technical: &metadata.TechnicalMetadata{BitDepth: 16}}
	for _, r := range []p.ImportReport{
		img.ImportReport(nil), img.ImportReport([]byte("unknown")),
		p.AnalyzeImport(nil, p.ImportSource{}), p.AnalyzeImport(img, p.ImportSource{Metadata: other}),
	} {
		if r.Status != p.ImportUnverified || len(r.Findings) != 0 || r.String() == "" {
			t.Fatal(r)
		}
	}
}

func TestImportReportIcons(t *testing.T) {
	data, err := p.EncodeBytes(&p.Image{Image: image.NewNRGBA(image.Rect(0, 0, 32, 32))}, "ico", nil)
	if err != nil {
		t.Fatal(err)
	}
	r := reportFixture(t, data)
	if r.Status != p.ImportLimited || r.Source.Entries < 2 || r.Findings[0].Code != "collection_subset" {
		t.Fatal(r, r.Source)
	}
}

func TestImportReportStoredPrecision(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bits   int
		status p.ImportStatus
	}{
		{"plain16.pgm", 8, p.ImportLimited}, {"raw16.pgm", 16, p.ImportNoIssue},
	} {
		data, err := os.ReadFile("testimgs/netpbm/" + tc.name)
		if err != nil {
			t.Fatal(err)
		}
		r := reportFixture(t, data)
		if r.Status != tc.status || r.Source.SampleBits != 16 || r.Decoded.SampleBits != tc.bits {
			t.Fatal(tc.name, r)
		}
	}
	for format, depth := range map[string]int{"qoi": 8, "farbfeld": 16} {
		data, err := p.EncodeBytes(&p.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}, format, nil)
		if err != nil {
			t.Fatal(err)
		}
		r := reportFixture(t, data)
		if r.Source.SampleBits != depth || r.Status != p.ImportNoIssue {
			t.Errorf("%s: %v", format, r)
		}
	}
}

func TestImportReportTexture(t *testing.T) {
	img := &p.Image{Format: "vtf", Image: image.NewNRGBA(image.Rect(0, 0, 2, 2))}
	m := &metadata.Metadata{Format: "vtf", Texture: &metadata.TextureMetadata{TextureCount: 2, MipmapCount: 3, FaceCount: 6}}
	r := p.AnalyzeImport(img, p.ImportSource{Metadata: m})
	if r.Status != p.ImportLimited || len(r.Findings) != 1 || r.Findings[0].Code != "texture_subset" {
		t.Fatal(r)
	}
}

func TestImportReportMixedChannels(t *testing.T) {
	data, err := os.ReadFile("testimgs/openexr/mixed_b44.exr")
	if err != nil {
		t.Fatal(err)
	}
	r := reportFixture(t, data)
	if r.Status != p.ImportLimited || !r.Decoded.Float || len(r.Findings) != 1 || r.Findings[0].Code != "channels" {
		t.Fatal(r)
	}
}
