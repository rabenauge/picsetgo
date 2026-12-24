package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCLIBNTX(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "archive.bin"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(input, testfixture.BNTX(), 0600); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{{"-texture-index", "1", "-mip-level", "1"}, {"-entry", "4"}} {
		if stdout, stderr, code := runCLI(t, append(args, "-o", output, input)...); code != 0 {
			t.Fatal(stdout, stderr)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 3 || color.NRGBAModel.Convert(img.At(2, 1)) != (color.NRGBA{byte(40 + i*40), 0, 0, 255}) {
			t.Fatalf("bad BNTX selection %v", args)
		}
	}
	if out, stderr, code := runCLI(t, "-entry", "4", "-metadata-json", input); code != 0 || !strings.Contains(out, "ASTC_6x6") || !strings.Contains(out, "clouds") {
		t.Fatal(out, stderr)
	}
}

func TestBNTXImportReportUsesSelectedTexture(t *testing.T) {
	input := filepath.Join(t.TempDir(), "archive.bntx")
	b := testfixture.BNTX()
	binary.LittleEndian.PutUint32(b[0x21c:], 0x1f0a)
	clear(b[0xc00:])
	if err := os.WriteFile(input, b, 0600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := runCLI(t, "-texture-index", "1", "-import-report-json", input)
	var report picsetgo.ImportReport
	if code != 0 || json.Unmarshal([]byte(out), &report) != nil || report.Source.SampleType != "Half Float" {
		t.Fatal(out, stderr)
	}
}
