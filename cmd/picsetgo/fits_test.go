package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCLIFITS(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "sky.fts"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(input, testfixture.FITS(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-entry", "1", "-metadata-json", input); code != 0 || !strings.Contains(out, "RGB") || !strings.Contains(out, "Example 1") || strings.Contains(out, "M 31") {
		t.Fatal(out, stderr)
	}
	if out, stderr, code := runCLI(t, "-entry", "0", "-metadata-policy", "preserve", "-o", output, input); code != 0 {
		t.Fatal(out, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.At(0, 0) != (color.Gray16{Y: 32768}) {
		t.Fatal(img.At(0, 0))
	}
	if out, stderr, code := runCLI(t, "-metadata-json", output); code != 0 || !strings.Contains(out, "M 31") {
		t.Fatal(out, stderr)
	}
}

func TestFITSExportAndAstronomyImport(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		file string
		src  []byte
		want string
	}{{"obs.xisf", testfixture.XISF(), "M42"}, {"obs.ser", testfixture.SER(), "Ana"}} {
		in := filepath.Join(dir, tc.file)
		if err := os.WriteFile(in, tc.src, 0600); err != nil {
			t.Fatal(err)
		}
		out := in + ".fits"
		if stdout, stderr, code := runCLI(t, "-entry", "1", "-fits-bitpix", "-32", "-metadata-policy", "preserve", "-o", out, in); code != 0 {
			t.Fatal(stdout, stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil || len(b) != 5760 || !bytes.Contains(b[:2880], []byte("BITPIX  =                  -32")) || !bytes.Contains(b[:2880], []byte(tc.want)) {
			t.Fatal(err, string(b))
		}
	}
}

func TestFITSObservationTransfer(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sky.fits")
	if err := os.WriteFile(in, testfixture.FITS(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, policy := range []string{"preserve", "none", "privacy"} {
		dest := filepath.Join(dir, policy+".fit")
		if out, stderr, code := runCLI(t, "-entry", "0", "-metadata-policy", policy, "-o", dest, in); code != 0 {
			t.Fatal(out, stderr)
		}
		b, err := os.ReadFile(dest)
		if err != nil || bytes.Contains(b, []byte("Example 1")) != (policy == "preserve") || bytes.Contains(b, []byte("Ada")) != (policy == "preserve") {
			t.Fatalf("%s: wrong observation data %v", policy, err)
		}
	}
}
