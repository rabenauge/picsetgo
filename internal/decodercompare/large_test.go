package main

import (
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// The optional corpus is prepared once outside the tests. Keep large
// photographs and the external fixture tools out of ordinary go test runs.
func largeFiles(t testing.TB) []string {
	t.Helper()
	root := os.Getenv("PICSETGO_LARGE")
	if root == "" {
		t.Skip("set PICSETGO_LARGE or run make benchmark-large")
	}
	list, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, entry := range list {
		name := entry.Name()
		if !entry.Type().IsRegular() || name == "SHA256SUMS" || strings.HasPrefix(name, "encode-") {
			continue
		}
		files = append(files, filepath.Join(root, name))
	}
	if len(files) == 0 {
		t.Fatal("empty photo corpus")
	}
	return files
}

func BenchmarkLarge(b *testing.B) {
	for _, file := range largeFiles(b) {
		b.Run(filepath.Base(file), func(b *testing.B) {
			data, err := os.ReadFile(file)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Compare this output between builds to check whole planes, including
// transparent color bytes and the padding in JPEG edge blocks.
func TestLargePixels(t *testing.T) {
	for _, file := range largeFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		img, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		h := sha256.New()
		fmt.Fprintf(h, "%T %v", img.Image, img.Bounds())
		switch p := img.Image.(type) {
		case *image.YCbCr:
			fmt.Fprint(h, p.SubsampleRatio, p.YStride, p.CStride)
			h.Write(p.Y)
			h.Write(p.Cb)
			h.Write(p.Cr)
		case *image.RGBA:
			h.Write(p.Pix)
		case *image.NRGBA:
			h.Write(p.Pix)
		default:
			t.Fatalf("%s: unexpected output %T", file, p)
		}
		t.Logf("%s %x %x", filepath.Base(file), sha256.Sum256(data), h.Sum(nil))
	}
}

func BenchmarkLargePreview(b *testing.B) {
	opts := picsetgo.PreviewOptions{MaxWidth: 128, MaxHeight: 128}
	for _, file := range largeFiles(b) {
		b.Run(filepath.Base(file), func(b *testing.B) {
			data, err := os.ReadFile(file)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := picsetgo.DecodePreviewBytes(b.Context(), data, opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// TestLargePreviewPixels reports all preview bytes for comparison across
// builds. The standard budgets used by the desktop preview consumer must
// also produce identical results for these large files.
func TestLargePreviewPixels(t *testing.T) {
	for _, file := range largeFiles(t) {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			opts := picsetgo.PreviewOptions{MaxWidth: 128, MaxHeight: 128}
			var reference [32]byte
			for _, budget := range []int{0, 320 << 20} {
				opts.MaxDecodedBytes = budget
				got, err := picsetgo.DecodePreviewBytes(t.Context(), data, opts)
				if err != nil {
					t.Fatalf("budget %d: %v", budget, err)
				}
				pixels, ok := got.Image.(*image.NRGBA)
				if !ok {
					t.Fatalf("unexpected preview %T", got.Image)
				}
				hash := sha256.Sum256(pixels.Pix)
				if budget == 0 {
					reference = hash
					t.Logf("%s %v %x", filepath.Base(file), pixels.Bounds(), hash)
				} else if hash != reference {
					t.Fatal("preview changed under the 320 MiB limit")
				}
			}
		})
	}
}
