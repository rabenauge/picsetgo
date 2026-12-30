package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
	stdtiff "golang.org/x/image/tiff"
	stdwebp "golang.org/x/image/webp"
)

func TestCLIWebPExport(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 31, 17))
	for y := range 17 {
		for x := range 31 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x*13 + 1), G: uint8(y*19 + 3), B: uint8(x*y + 7), A: uint8(x*17 + y)})
		}
	}
	input := filepath.Join(dir, "source.png")
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, pngData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "result.webp")
	var previousLossy []byte
	for _, tc := range []struct {
		flags []string
		lossy bool
	}{
		{},
		{flags: []string{"-webp-low-memory"}},
		{flags: []string{"-webp-fast"}},
		{flags: []string{"-webp-quality", "20"}, lossy: true},
		{flags: []string{"-webp-quality", "90"}, lossy: true},
	} {
		args := append(tc.flags, "-o", output, input)
		if _, stderr, code := runCLI(t, args...); code != 0 {
			t.Fatalf("%v: %s", tc.flags, stderr)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := stdwebp.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Bounds() != src.Bounds() {
			t.Fatal(decoded.Bounds())
		}
		if tc.lossy {
			if !bytes.Contains(data, []byte("VP8 ")) || bytes.Equal(data, previousLossy) {
				t.Fatalf("%v did not produce distinct VP8 output", tc.flags)
			}
			previousLossy = data
		}
		for y := range 17 {
			for x := range 31 {
				want := src.NRGBAAt(x, y)
				got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
				if got.A != want.A || (!tc.lossy && got != want) {
					t.Fatalf("%v at (%d,%d): got %v, source %v", tc.flags, x, y, got, want)
				}
			}
		}
	}
	for _, args := range [][]string{
		{"-webp-fast", "-webp-low-memory", "-o", output, input},
		{"-webp-fast", "-webp-quality", "85", "-o", output, input},
		{"-webp-low-memory", "-webp-quality", "85", "-o", output, input},
		{"-webp-low-memory", "-o", filepath.Join(dir, "bad.png"), input},
	} {
		if _, stderr, code := runCLI(t, args...); code != 2 {
			t.Errorf("%v: got exit %d, want 2 (%s)", args, code, stderr)
		}
	}
}

func TestCLIResavesNativeILBMMode(t *testing.T) {
	for _, tc := range []struct {
		file, mode string
		planes     int
	}{
		{"ilbm_ehb_6plane.iff", "ehb", 6},
		{"24.iff", "truecolor-24", 24},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			input := filepath.Join("..", "..", "testimgs", "iff", tc.file)
			output := filepath.Join(t.TempDir(), "copy.iff")
			if _, stderr, code := runCLI(t, "-o", output, input); code != 0 {
				t.Fatalf("default ILBM export: %s", stderr)
			}
			img, err := picsetgo.DecodeFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["mode"] != tc.mode || img.Meta["planes"] != tc.planes {
				t.Fatalf("saved mode=%v planes=%v, want %s with %d planes", img.Meta["mode"], img.Meta["planes"], tc.mode, tc.planes)
			}
		})
	}
}

func TestCLIPNGToTrueColorILBM(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.png")
	output := filepath.Join(dir, "output.iff")
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	want := color.NRGBA{R: 13, G: 92, B: 203, A: 255}
	src.SetNRGBA(0, 0, want)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runCLI(t, "-ilbm-24bit", "-o", output, input); code != 0 {
		t.Fatalf("PNG to ILBM exit=%d: %s", code, stderr)
	}
	img, err := picsetgo.DecodeFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["planes"] != 24 || img.At(0, 0) != want || img.At(1, 0) != (color.NRGBA{}) {
		t.Fatalf("planes=%v, pixels=%v %v", img.Meta["planes"], img.At(0, 0), img.At(1, 0))
	}
}

func TestCLIRejectsILBM24ForOtherOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "wrong.png")
	_, stderr, code := runCLI(t, "-ilbm-24bit", "-o", output, ppmInput(t))
	if code != 2 || stderr == "" {
		t.Fatalf("non-ILBM export exit=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unexpected output file or stat error: %v", err)
	}
}

func TestCLIPNGToJPEGAndOtherRasterExports(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.png")
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	src.SetNRGBA(0, 0, color.NRGBA{R: 133, A: 57})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		ext, signature string
		preview        bool
	}{
		{"jpg", "\xff\xd8", true},
		{"tif", "II\x2a\x00", false},
		{"bmp", "BM", false},
		{"exr", "\x76\x2f\x31\x01", false},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			output := filepath.Join(dir, "output."+tc.ext)
			args := []string{"-o", output, input}
			if tc.preview {
				args = append([]string{"-preview", "-jpeg-quality", "90"}, args...)
			}
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if tc.preview && !bytes.HasPrefix([]byte(stdout), []byte("\x1bP")) {
				t.Fatalf("missing sixel preview: %q", stdout)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(data, []byte(tc.signature)) {
				t.Fatalf("wrong %s signature: %x", tc.ext, data)
			}
		})
	}
}

func TestCLIImplicitTIFFOutputPreservesInput(t *testing.T) {
	var source bytes.Buffer
	if err := stdtiff.Encode(&source, image.NewGray(image.Rect(0, 0, 2, 1)), nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"album.tif", "album.tiff"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, name)
			if err := os.WriteFile(input, source.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			if name != "album.tif" {
				if err := os.Link(input, filepath.Join(dir, "album.tif")); err != nil {
					t.Skipf("hard links unavailable: %v", err)
				}
			}
			if _, stderr, code := runCLI(t, "-format", "tiff", input); code != 2 {
				t.Errorf("implicit output exit = %d, stderr = %q", code, stderr)
			}
			after, err := os.ReadFile(input)
			if err != nil || !bytes.Equal(source.Bytes(), after) {
				t.Fatalf("input changed on implicit export: %v", err)
			}
			if _, stderr, code := runCLI(t, "-o", filepath.Join(dir, "copy.tif"), input); code != 0 {
				t.Fatalf("explicit output exit = %d, stderr = %q", code, stderr)
			}
		})
	}
}
