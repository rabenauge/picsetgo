package main

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCLIRealFileRegressions(t *testing.T) {
	for _, tc := range []struct {
		file, reference, format, variant string
		width, height, rgbDelta          int
		warning                          bool
	}{
		{"amiga/copying.info", "amiga/copying.normal.png", "amigaicon", "newicon", 18, 30, 0, false},
		{"amiga/moving.info", "amiga/moving.normal.png", "amigaicon", "glowicon", 21, 30, 0, false},
		{"dds/bc3-srgb.dds", "dds/bc3-srgb.reference.png", "dds", "", 256, 256, 1, true},
	} {
		t.Run(tc.file, func(t *testing.T) {
			base := filepath.Join("..", "..", "testimgs", "regression")
			input := filepath.Join(base, tc.file)
			output := filepath.Join(t.TempDir(), "out.png")
			stdout, stderr, code := runCLI(t, "-o", output, input)
			if code != 0 || (stderr != "") != tc.warning || (tc.warning && !strings.Contains(stderr, "mipmap")) {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			got, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			rawReference, err := os.ReadFile(filepath.Join(base, tc.reference))
			if err != nil {
				t.Fatal(err)
			}
			want, err := png.Decode(bytes.NewReader(rawReference))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != want.Bounds() {
				t.Fatalf("bounds=%v want %v", got.Bounds(), want.Bounds())
			}
			for y := 0; y < tc.height; y++ {
				for x := 0; x < tc.width; x++ {
					a := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
					b := color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
					if a.A != b.A {
						t.Fatalf("pixel(%d,%d) alpha=%d want %d", x, y, a.A, b.A)
					}
					for _, pair := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
						delta := int(pair[0]) - int(pair[1])
						if delta < 0 {
							delta = -delta
						}
						if delta > tc.rgbDelta {
							t.Fatalf("pixel(%d,%d)=%v want %v", x, y, a, b)
						}
					}
				}
			}
			stdout, stderr, code = runCLI(t, "-info-json", input)
			if code != 0 || (stderr != "") != tc.warning {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			var info struct {
				Format     string         `json:"format"`
				Width      int            `json:"width"`
				Height     int            `json:"height"`
				FrameCount int            `json:"frameCount"`
				Meta       map[string]any `json:"meta"`
				Warnings   []string       `json:"warnings"`
			}
			if err := json.Unmarshal([]byte(stdout), &info); err != nil {
				t.Fatal(err)
			}
			if info.Format != tc.format || info.Width != tc.width || info.Height != tc.height || info.FrameCount != 1 || (len(info.Warnings) > 0) != tc.warning {
				t.Fatalf("info=%+v", info)
			}
			if tc.variant != "" && info.Meta["variant"] != tc.variant {
				t.Fatalf("metadata=%v", info.Meta)
			}
		})
	}
}

func TestCameraRAWInfoWithoutExtension(t *testing.T) {
	data := testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	path := filepath.Join(t.TempDir(), "camera")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, "-info-json", path)
	var info struct {
		Format        string
		Width, Height int
		Meta          struct {
			RawFormat       string
			EmbeddedPreview bool
		}
	}
	if err := json.Unmarshal([]byte(stdout), &info); err != nil || code != 0 || info.Format != "cameraraw" || info.Meta.RawFormat != "nef" || !info.Meta.EmbeddedPreview || info.Width != 570 || info.Height != 375 {
		t.Fatalf("info: %+v, error %v, status %d, stderr %s", info, err, code, stderr)
	}
}

func TestCameraRAWConversionPreviewWarning(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.nef")
	data := testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", filepath.Join(dir, "output.png"), input)
	if code != 0 || !strings.Contains(msg, "embedded preview") || !strings.Contains(msg, "2") {
		t.Fatalf("exit %d: %s", code, msg)
	}
}
