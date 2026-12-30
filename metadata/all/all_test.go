package all_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestDetectRegisteredFormats(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ want, header string }{
		{"iff", "FORM\x00\x00\x00\x04RGB8"}, {"iff", "FORM\x00\x00\x00\x04RGBN"}, {"iff", "FORM\x00\x00\x00\x04DEEP"},
		{"iff", "FORM\x00\x00\x00\x04ILBM"}, {"iff", "FORM\x00\x00\x00\x04ANIM"},
		{"png", "\x89PNG\r\n\x1a\n"}, {"jpeg", "\xff\xd8\xff\xe0"},
		{"ani", "RIFF\x04\x00\x00\x00ACON"}, {"webp", "RIFF\x04\x00\x00\x00WEBP"}, {"tiff", "II*\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00"}, {"tiff", "MM\x00+"},
		{"psd", "8BPS\x00\x02"}, {"gif", "GIF89a"}, {"openexr", "\x76\x2f\x31\x01"},
		{"radiance", "#?RGBE\n"}, {"dds", "DDS "}, {"ktx1", "\xabKTX 11\xbb\r\n\x1a\n"}, {"ktx2", "\xabKTX 20\xbb\r\n\x1a\n"},
		{"jpegxl", "\xff\x0a"}, {"jpegxl", "\x00\x00\x00\x0cJXL \r\n\x87\n"},
		{"jp2", "\x00\x00\x00\x0cjP  \r\n\x87\n"}, {"j2k", "\xff\x4f\xff\x51"},
		{"jpegxr", "II\xbc\x01"}, {"avif", "\x00\x00\x00\x14ftypmif1\x00\x00\x00\x00avif"},
		{"heic", "\x00\x00\x00\x10ftypheix\x00\x00\x00\x00"},
		{"heif", "\x00\x00\x00\x10ftypmif1\x00\x00\x00\x00"},
		{"tga", string(make([]byte, 26)) + "TRUEVISION-XFILE.\x00"},
		{"cameraraw", "FUJIFILMCCD-RAW "},
		{"iff", "FORM\x00\x00\x00\x04RGFX"}, {"iff", "FORM\x00\x00\x00\x04IMAG"}, {"mayaiff", "FOR4\x00\x00\x00\x04CIMG"},
		{"bmp", "BM"}, {"amigaicon", "\xe3\x10\x00\x01"}, {"icns", "icns"},
		{"ico", "\x00\x00\x01\x00\x01\x00" + string(make([]byte, 8)) + "\x08\x00\x00\x00\x16\x00\x00\x00\x89PNG\r\n\x1a\n"},
		{"cur", "\x00\x00\x02\x00\x01\x00" + string(make([]byte, 8)) + "\x08\x00\x00\x00\x16\x00\x00\x00\x89PNG\r\n\x1a\n"},
		{"", "RIFF\x04\x00\x00\x00WAVE"}, {"", "FORM\x00\x00\x00\x04AIFF"},
		{"", "\x00\x00\x00\x10ftypisomavif"}, {"", ""}, {"", "\xff"},
	} {
		got, err := all.Detect(t.Context(), bytes.NewReader([]byte(tc.header)), int64(len(tc.header)))
		if tc.want == "" {
			if !errors.Is(err, metadata.ErrUnsupported) {
				t.Errorf("accepted %q as %q: %v", tc.header, got, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q %v, want %q", tc.header, got, err, tc.want)
			continue
		}
		if _, err := r.Capabilities(got); err != nil {
			t.Error(err)
		}
	}
}
func TestDetectRAWBeforeTIFF(t *testing.T) {
	data := testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	path := filepath.Join(t.TempDir(), "misleading.tif")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.ReadFile(t.Context(), "", path)
	if err != nil || m.Format != "cameraraw" || m.Variant != "nef" {
		t.Fatalf("RAW detection: %v %v", m, err)
	}
	if err := r.RemoveFile(t.Context(), "", path, metadata.Title); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("RAW write: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, data) {
		t.Fatal("RAW changed")
	}
}
