package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	stdtiff "golang.org/x/image/tiff"
)

// Run the real main in a child process to verify exit codes and stream wiring.
func TestCLIProcess(t *testing.T) {
	if os.Getenv("PICSETGO_CLI_TEST_PROCESS") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"picsetgo"}, os.Args[i+1:]...)
			break
		}
	}
	main()
	t.Fatal("main returned without exiting")
}

func runCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run("picsetgo", args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func runCLIProcess(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, append([]string{"-test.run=^TestCLIProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "PICSETGO_CLI_TEST_PROCESS=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("CLI timeout: %v", ctx.Err())
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}

func TestCLIProcessBoundary(t *testing.T) {
	input := ppmInput(t)
	output := filepath.Join(t.TempDir(), "process.png")
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"help", []string{"-h"}, 0},
		{"info", []string{"-info-json", input}, 0},
		{"conversion", []string{"-o", output, input}, 0},
		{"missing argument", nil, 2},
		{"bad flag", []string{"-no-such-flag"}, 2},
		{"missing file", []string{input + ".missing"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runCLIProcess(t, tc.args...)
			wantOut, wantErr, wantCode := runCLI(t, tc.args...)
			if code != tc.code || code != wantCode || stdout != wantOut || stderr != wantErr {
				t.Fatalf("process=(%d, %q, %q), direct=(%d, %q, %q), want exit %d", code, stdout, stderr, wantCode, wantOut, wantErr, tc.code)
			}
		})
	}
}

func ppmInput(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.not-a-ppm-extension")
	if err := os.WriteFile(path, append([]byte("P6\n2 1\n255\n"), 255, 0, 0, 0, 255, 0), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIFormatsJSON(t *testing.T) {
	stdout, stderr, code := runCLI(t, "-formats-json")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	var infos []picsetgo.FormatInfo
	if err := json.Unmarshal([]byte(stdout), &infos); err != nil {
		t.Fatal(err)
	}
	if len(infos) != len(picsetgo.RegisteredFormatInfos()) {
		t.Fatal("CLI omitted registered formats")
	}
	found := map[string]bool{}
	for _, info := range infos {
		found[info.Format] = true
	}
	if !found["bmp"] || !found["ico"] || !found["anim"] || !found["tiff"] || !found["tim"] || !found["tim2"] || !found["heic"] || !found["avif"] || !found["openexr"] || !found["phm"] {
		t.Fatalf("missing formats: %v", found)
	}
}

func TestCLIInfoDoesNotWriteOutput(t *testing.T) {
	in := ppmInput(t)
	out := filepath.Join(t.TempDir(), "must-not-exist.png")
	stdout, stderr, code := runCLI(t, "-info", "-o", out, in)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "format=ppm width=2 height=1") {
		t.Fatalf("exit=%d out=%s err=%s", code, stdout, stderr)
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("info command created output: %v", err)
	}
}

func TestCLIConversionAndFormatSelection(t *testing.T) {
	for _, tc := range []struct {
		name, format, ext string
		defaultPath       bool
	}{
		{"default PNG", "", ".png", true}, {"inferred PNG", "", ".PNG", false}, {"inferred GIF", "", ".GiF", false},
		{"explicit format wins", "PNG", ".gif", false}, {"default GIF path", "gif", ".gif", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := ppmInput(t)
			original, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "converted"+tc.ext)
			var args []string
			if tc.format != "" {
				args = append(args, "-format", tc.format)
			}
			if tc.defaultPath {
				out = strings.TrimSuffix(in, filepath.Ext(in)) + tc.ext
			} else {
				args = append(args, "-o", out)
			}
			args = append(args, in)
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "wrote "+out) {
				t.Fatalf("exit=%d out=%s err=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var img image.Image
			if strings.EqualFold(tc.format, "png") || (tc.format == "" && strings.EqualFold(tc.ext, ".png")) {
				img, err = png.Decode(bytes.NewReader(data))
			} else {
				img, err = gif.Decode(bytes.NewReader(data))
			}
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Size() != image.Pt(2, 1) {
				t.Fatalf("output bounds=%v", img.Bounds())
			}
			for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
				if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
					t.Fatalf("pixel%d=%v want %v", x, got, want)
				}
			}
			after, err := os.ReadFile(in)
			if err != nil || !bytes.Equal(original, after) {
				t.Fatal("conversion changed input")
			}
		})
	}
}

func TestCLIErrorsAndExitCodes(t *testing.T) {
	in := ppmInput(t)
	bad := filepath.Join(t.TempDir(), "damaged.bmp")
	if err := os.WriteFile(bad, []byte("BM"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		args    []string
		code    int
		message string
	}{
		{"missing argument", nil, 2, "usage:"},
		{"too many arguments", []string{in, in}, 2, "usage:"},
		{"bad flag", []string{"-no-such-flag"}, 2, "flag provided but not defined"},
		{"missing file", []string{in + ".missing"}, 1, "error:"},
		{"recognized corruption", []string{bad}, 1, "decode bmp:"},
		{"unsupported export", []string{"-format", "unknown-format", in}, 2, "unsupported output format"},
		{"unwritable target", []string{"-o", filepath.Join(t.TempDir(), "missing-dir", "out.png"), in}, 1, "error:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, code := runCLI(t, tc.args...)
			if code != tc.code || !strings.Contains(stderr, tc.message) {
				t.Fatalf("exit=%d stderr=%q, want %d containing %q", code, stderr, tc.code, tc.message)
			}
		})
	}
}

func TestCLITIFFToPNG(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	source.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	source.SetNRGBA(1, 0, color.NRGBA{0, 255, 0, 128})
	var encoded bytes.Buffer
	if err := stdtiff.Encode(&encoded, source, &stdtiff.Options{Compression: stdtiff.Deflate}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "sample.tiff")
	output := filepath.Join(dir, "output.png")
	if err := os.WriteFile(input, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, "-o", output, input)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for x, want := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 128}} {
		if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
			t.Fatalf("PNG pixel(%d,0)=%v, want %v", x, got, want)
		}
	}
}

func TestCLITIMToPNG(t *testing.T) {
	input := filepath.Join("..", "..", "testimgs", "tim", "run.tim")
	output := filepath.Join(t.TempDir(), "run.png")
	stdout, stderr, code := runCLI(t, "-o", output, input)
	if code != 0 || stderr != "warning: TIM reserved flag bits are set; ignored\n" || !strings.Contains(stdout, "format=tim width=256 height=256") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 256, 256) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for _, tc := range []struct {
		x, y int
		want color.NRGBA
	}{
		{0, 0, color.NRGBA{}},
		{0, 128, color.NRGBA{R: 107, G: 82, B: 66, A: 255}},
		{255, 255, color.NRGBA{}},
	} {
		if got := color.NRGBAModel.Convert(img.At(tc.x, tc.y)); got != tc.want {
			t.Fatalf("pixel(%d,%d)=%v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestCLITIM2ToPNG(t *testing.T) {
	// Standard 16-byte file header, 48-byte picture header, 16-byte image area.
	data := make([]byte, 80)
	copy(data, "TIM2")
	data[4], data[6] = 4, 1
	data[16], data[24], data[28] = 64, 16, 48
	data[33], data[35], data[36], data[38] = 1, 3, 2, 1
	copy(data[64:], []byte{255, 0, 0, 128, 0, 255, 0, 64})
	dir := t.TempDir()
	input, output := filepath.Join(dir, "image.wrong-extension"), filepath.Join(dir, "output.png")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, "-o", output, input)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "format=tim2 width=2 height=1") {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	encoded, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 128}} {
		if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
			t.Fatalf("pixel%d=%v, want %v", x, got, want)
		}
	}
}

func TestAutoOrientExport(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(in, testfixture.OrientedPNG(t, 6), 0600); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if run("picsetgo", []string{"-auto-orient", "-o", out, in}, &log, &log) != 0 {
		t.Fatal(log.String())
	}
	img, err := picsetgo.DecodeFile(out)
	if err != nil || img.Bounds().Size() != image.Pt(2, 3) {
		t.Fatal(img, err)
	}
}

func TestPixelReportCLI(t *testing.T) {
	dir := t.TempDir()
	input, jpg, output := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), filepath.Join(dir, "out.png")
	var b bytes.Buffer
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(1, 0, color.NRGBA{R: 255, A: 123})
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	invoke := func(want int, args ...string) {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if got := run("picsetgo", append(args, input), &stdout, &stderr); got != want {
			t.Fatalf("%v: got %d: %s %s", args, got, stdout.String(), stderr.String())
		}
	}
	if err := os.WriteFile(jpg, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(1, "-pixel-report-json", "-strict-pixels", "-o", jpg)
	var r picsetgo.PixelReport
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Status != picsetgo.PixelsChanged || r.LostTransparency != 2 {
		t.Fatal(stdout.String(), err)
	}
	if got, err := os.ReadFile(jpg); err != nil || string(got) != "existing" {
		t.Fatal("overwrote destination", err)
	}
	invoke(0, "-pixel-report", "-metadata-policy", "none", "-o", jpg)
	if !strings.Contains(stderr.String(), "transparency") {
		t.Fatal(stderr.String())
	}
	invoke(0, "-strict-pixels", "-pixel-report-json", "-metadata-policy", "preserve", "-o", output)
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Status != picsetgo.PixelsIdentical {
		t.Fatal(stdout.String(), err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatal(err)
	}
	invoke(2, "-pixel-report", "-info")
	invoke(2, "-pixel-report-json", "-preview")
	invoke(2, "-pixel-report", "-metadata-json")
}

func TestImportReportCLI(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "in.pfm")
	output := filepath.Join(dir, "in.png")
	data, err := os.ReadFile("../../testimgs/netpbm/gray-le.pfm")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	invoke := func(want int, args ...string) {
		t.Helper()
		stdout.Reset()
		stderr.Reset()
		if got := run("picsetgo", append(args, input), &stdout, &stderr); got != want {
			t.Fatalf("%v: got %d: %s %s", args, got, stdout.String(), stderr.String())
		}
	}
	invoke(0, "-import-report")
	if !strings.Contains(stderr.String(), "8-bit") || stdout.Len() != 0 {
		t.Fatal(stdout.String(), stderr.String())
	}
	invoke(0, "-import-report-json")
	var r picsetgo.ImportReport
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Status != picsetgo.ImportLimited || r.Source.SampleBits != 32 {
		t.Fatal(stdout.String(), err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("inspection wrote output", err)
	}
	invoke(0, "-import-report-json", "-pixel-report-json", "-strict-pixels", "-o", output)
	var both struct {
		ImportReport picsetgo.ImportReport
		PixelReport  picsetgo.PixelReport
	}
	if err := json.Unmarshal(stdout.Bytes(), &both); err != nil || both.ImportReport.Status != picsetgo.ImportLimited || both.PixelReport.Status != picsetgo.PixelsIdentical {
		t.Fatal(stdout.String(), err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatal(err)
	}
	invoke(2, "-import-report-json", "-preview")
	invoke(2, "-import-report-json", "-info-json")
	invoke(2, "-import-report", "-metadata-json")
	invoke(2, "-import-report", "-export-all", "-o", output)
	input = "../../testimgs/gif/disposal-transparent.gif"
	invoke(0, "-entry", "2", "-import-report-json")
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil || r.Status != picsetgo.ImportNoIssue || r.Source.EntryIndex == nil || *r.Source.EntryIndex != 2 || r.Source.Frames != 1 {
		t.Fatal(stdout.String(), err)
	}
}
