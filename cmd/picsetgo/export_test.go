package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/gif"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/capabilities"
)

// This encoder exists only in the test binary (including child processes).
// Its format name differs from both extensions to catch CLI hard-coding.
type cliTestEncoder struct{ fail bool }

func (e cliTestEncoder) FormatInfo() picsetgo.ExportFormatInfo {
	if e.fail {
		return picsetgo.ExportFormatInfo{FormatInfo: picsetgo.FormatInfo{Format: "test-failure", Extensions: []string{".failure"}, MimeTypes: []string{"image/x-test-failure"}}}
	}
	return picsetgo.ExportFormatInfo{FormatInfo: picsetgo.FormatInfo{Format: "test-export", Extensions: []string{".psgtest", ".psgalias"}, MimeTypes: []string{"image/x-test-export"}}}
}

func (e cliTestEncoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	_, err := fmt.Fprintf(w, "custom %dx%d frames=%d", img.Bounds().Dx(), img.Bounds().Dy(), len(img.Frames))
	if err != nil {
		return err
	}
	if e.fail {
		return errors.New("test encoder failure")
	}
	return nil
}

func init() {
	for _, e := range []picsetgo.Encoder{cliTestEncoder{}, cliTestEncoder{fail: true}} {
		if err := picsetgo.RegisterEncoder(e); err != nil {
			panic(err)
		}
	}
}

func TestCLIExportFormatsJSON(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-export-formats-json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var infos []picsetgo.ExportFormatInfo
	if err := json.Unmarshal([]byte(stdout), &infos); err != nil {
		t.Fatal(err)
	}
	if len(infos) != len(picsetgo.RegisteredExportFormatInfos()) {
		t.Fatal("missing export metadata")
	}
	seen := map[string]picsetgo.ExportFormatInfo{}
	for _, info := range infos {
		seen[info.Format] = info
	}
	if !seen["avif"].SupportsPartialAlpha || seen["avif"].MaxBitDepth != 8 || !seen["gif"].SupportsAnimation || seen["png"].MaxBitDepth != 16 || seen["test-export"].Extensions[0] != ".psgtest" {
		t.Fatalf("metadata=%+v", seen)
	}
	// Decoder-list precedence remains unchanged; it must not list encoders.
	stdout, stderr, code = runCLI(t, "-formats-json", "-export-formats-json")
	if code != 0 || stderr != "" || strings.Contains(stdout, "test-export") {
		t.Fatalf("precedence: %d %s %s", code, stdout, stderr)
	}
}

func TestCLIQOIExport(t *testing.T) {
	input, _ := metadataPNG(t)
	for _, ext := range []string{".qoi", ".bin"} {
		out := filepath.Join(t.TempDir(), "output"+ext)
		args := []string{"-o", out, input}
		if ext == ".bin" {
			args = append([]string{"-format", "qoi"}, args...)
		}
		if _, stderr, code := runCLI(t, args...); code != 0 {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
		got, err := picsetgo.DecodeFile(out)
		if err != nil || got.Format != "qoi" {
			t.Fatalf("QOI export %s: %v, %v", ext, got, err)
		}
	}
}

func TestCLICustomExportDiscovery(t *testing.T) {
	for _, tc := range []struct {
		name, format, ext string
		defaultPath       bool
	}{
		{"extension", "", ".PSGTEST", false}, {"alias", "", ".psgalias", false},
		{"explicit", "TEST-EXPORT", ".png", false}, {"default extension", "test-export", ".psgtest", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := ppmInput(t)
			output := filepath.Join(t.TempDir(), "converted"+tc.ext)
			var args []string
			if tc.format != "" {
				args = append(args, "-format", tc.format)
			}
			if tc.defaultPath {
				output = strings.TrimSuffix(input, filepath.Ext(input)) + tc.ext
			} else {
				args = append(args, "-o", output)
			}
			args = append(args, input)
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "wrote "+output) {
				t.Fatalf("exit=%d out=%s err=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil || string(data) != "custom 2x1 frames=0" {
				t.Fatalf("output=%q,%v", data, err)
			}
		})
	}
	_, help, code := runCLI(t, "-h")
	if code != 0 || !strings.Contains(help, "test-export") {
		t.Fatalf("help omits registered format: %d %s", code, help)
	}
}

func TestCLIExportAnimationMode(t *testing.T) {
	input := filepath.Join("..", "..", "testimgs", "iff", "anim5_transparent.iff")
	for _, tc := range []struct {
		mode   string
		frames int
	}{{"auto", 3}, {"first", 1}, {"all", 3}} {
		t.Run(tc.mode, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "out.gif")
			_, stderr, code := runCLI(t, "-animation", tc.mode, "-o", output, input)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stderr=%s", code, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gif.DecodeAll(bytes.NewReader(data))
			if err != nil || len(g.Image) != tc.frames {
				t.Fatalf("frames=%v err=%v", g, err)
			}
		})
	}
	for _, tc := range []struct {
		name, format, mode, message string
		code                        int
	}{
		{"unsupported animation", "png", "all", "does not support animation", 1},
		{"invalid mode", "gif", "invalid", "unsupported animation mode", 2},
		{"encoder error", "test-failure", "auto", "test encoder failure", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "existing.out")
			if err := os.WriteFile(output, []byte("keep me"), 0600); err != nil {
				t.Fatal(err)
			}
			_, stderr, code := runCLI(t, "-animation", tc.mode, "-format", tc.format, "-o", output, input)
			if code != tc.code || !strings.Contains(stderr, tc.message) {
				t.Fatalf("exit=%d stderr=%s", code, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil || string(data) != "keep me" {
				t.Fatalf("failed export changed target: %q %v", data, err)
			}
		})
	}
}

func TestCLIUnknownOutputExtensionKeepsPNGFallback(t *testing.T) {
	output := filepath.Join(t.TempDir(), "image.unknown")
	_, stderr, code := runCLI(t, "-o", output, ppmInput(t))
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestCLIFormatCapabilities(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-format-capabilities", "PNG")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var png capabilities.Format
	if err := json.Unmarshal([]byte(stdout), &png); err != nil {
		t.Fatal(err)
	}
	if png.Format != "png" || !png.CanDecode || !png.CanEncode || png.Decoder.Format != "png" || png.Encoder.MaxBitDepth != 16 || !png.Metadata.CanRead || !png.Metadata.CanWriteICC {
		t.Fatalf("PNG capabilities %+v", png)
	}

	stdout, stderr, code = runCLI(t, "-format-capabilities", "all")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var list []capabilities.Format
	if err := json.Unmarshal([]byte(stdout), &list); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]capabilities.Format)
	for _, c := range list {
		byName[c.Format] = c
	}
	for name, key := range map[string]string{
		"ilbm": "iff", "pbm": "iff", "acbm": "iff", "anim": "iff",
		"rgb8": "iff", "rgbn": "iff", "deep": "iff", "macpaint": "macpaint",
		"xyze": "radiance", "heif": "heif", "tex0": "tex0",
	} {
		if m := byName[name].Metadata; m == nil || m.Format != key {
			t.Errorf("%s metadata %+v, want %q", name, m, key)
		}
	}
	if c := byName["test-export"]; !c.CanEncode || c.CanDecode || c.Metadata != nil {
		t.Errorf("custom encoder %+v", c)
	}
	if c := byName["dcx"]; !c.CanDecode || c.CanEncode || c.Encoder != nil || c.Metadata == nil || !c.Metadata.CanRead || !c.Metadata.CanWrite {
		t.Errorf("expected DCX import and metadata editing only, got %+v", c)
	}
	if c := byName["tex0"]; c.PaletteExtension != ".plt0" {
		t.Errorf("TEX0 companion %q", c.PaletteExtension)
	}
	if m := byName["j2k"].Metadata; m == nil || !m.CanRead || m.CanWrite {
		t.Errorf("expected read-only J2K metadata, got %+v", m)
	}
}

func TestCLIFormatCapabilitiesRejectsInvalidQueries(t *testing.T) {
	for _, args := range [][]string{
		{"-format-capabilities", "unknown"},
		{"-format-capabilities", "all", "input.png"},
		{"-format-capabilities", "jpeg", "-strip-metadata"},
		{"-format-capabilities", "png", "-metadata-capabilities", "all"},
	} {
		if stdout, _, code := runCLI(t, args...); code != 2 || stdout != "" {
			t.Errorf("%v returned %d and %d output bytes", args, code, len(stdout))
		}
	}
}

func TestCLIPHMCapabilities(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-format-capabilities", "phm")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var c capabilities.Format
	if err := json.Unmarshal([]byte(stdout), &c); err != nil {
		t.Fatal(err)
	}
	if !c.CanDecode || c.CanEncode || c.Decoder == nil || len(c.Decoder.Extensions) != 1 || c.Decoder.Extensions[0] != ".phm" {
		t.Fatalf("PHM format %+v", c)
	}
	if d := c.DecoderCapabilities; d == nil || d.MaxBitDepth != 16 || d.SupportsHDR == nil || !*d.SupportsHDR || d.SupportsTransparency == nil || *d.SupportsTransparency {
		t.Fatalf("PHM decoder %+v", d)
	}
	if m := c.Metadata; m == nil || m.Format != "netpbm" || !m.CanRead || m.CanWrite {
		t.Fatalf("PHM metadata %+v", m)
	}
}
