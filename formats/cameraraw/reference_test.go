package cameraraw_test

import (
	"bytes"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/cameraraw"
)

const referenceDir = "../../testimgs/cameraraw"

type rawReference struct {
	File, Model, SHA256 string
	Hint                string
	Orientation         int
	Preview, Thumbnail  referenceRaster
}

type referenceRaster struct {
	Width, Height   int
	Tag, RGBASHA256 string
	MeanRGB         [4]string
}

func readReferences(t *testing.T) []rawReference {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(referenceDir, "references.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries []rawReference
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	return entries
}

// Hash stored-orientation RGBA8 rows using the same conversion as for the
// independently extracted reference images. Limit scratch space to one row.
func checkRaster(t *testing.T, img image.Image, want referenceRaster) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() != want.Width || b.Dy() != want.Height {
		t.Fatalf("%s: got %v, want %dx%d", want.Tag, b, want.Width, want.Height)
	}
	if wrapped, ok := img.(*picsetgo.Image); ok {
		img = wrapped.Image
	}
	h := sha256.New()
	var sums [4][3]int64
	var counts [4]int64
	row := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		draw.Draw(row, row.Bounds(), img, image.Pt(b.Min.X, y), draw.Src)
		h.Write(row.Pix)
		half := 0
		if y-b.Min.Y >= b.Dy()/2 {
			half = 2
		}
		for x := 0; x < b.Dx(); x++ {
			q := half
			if x >= b.Dx()/2 {
				q++
			}
			counts[q]++
			for channel := range 3 {
				sums[q][channel] += int64(row.Pix[4*x+channel])
			}
		}
	}
	// Pillow uses a different JPEG implementation. Compare mean RGB values
	// per quadrant, allowing two code values per channel for codec rounding.
	for q, encoded := range want.MeanRGB {
		expected, err := hex.DecodeString(encoded)
		if err != nil || len(expected) != 3 {
			t.Fatalf("invalid reference mean color %q", encoded)
		}
		for c := range 3 {
			mean := (sums[q][c] + counts[q]/2) / counts[q]
			diff := mean - int64(expected[c])
			if diff < -2 || diff > 2 {
				t.Errorf("%s quadrant %d channel %d mean %d, want %d ±2", want.Tag, q, c, mean, expected[c])
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != want.RGBASHA256 {
		t.Errorf("%s: RGBA8 SHA-256 %s, want %s", want.Tag, got, want.RGBASHA256)
	}
}

func checkCameraReference(t *testing.T, f io.ReadSeeker, ref rawReference) {
	t.Helper()
	rewind := func(t *testing.T) {
		t.Helper()
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("metadata", func(t *testing.T) {
		rewind(t)
		var m map[string]any
		var err error
		if ref.Hint == "" {
			m, err = cameraraw.DecodeMetadata(f)
		} else {
			m, err = cameraraw.DecodeMetadataFormat(t.Context(), f, ref.Hint)
		}
		if err != nil {
			t.Fatal(err)
		}
		if got, want := m["rawFormat"], strings.TrimPrefix(filepath.Ext(ref.File), "."); got != want {
			t.Errorf("rawFormat = %v, want %s", got, want)
		}
		if got := m["model"]; got != ref.Model {
			t.Errorf("model = %q, want %q", got, ref.Model)
		}
		if ref.Orientation != 0 && m["orientation"] != ref.Orientation {
			t.Errorf("orientation = %v, want %d", m["orientation"], ref.Orientation)
		}
	})
	t.Run("preview", func(t *testing.T) {
		rewind(t)
		var img image.Image
		var err error
		if ref.Hint == "" {
			img, err = cameraraw.Decode(f)
		} else {
			img, err = cameraraw.DecodeFormat(t.Context(), f, ref.Hint)
		}
		if err != nil {
			t.Fatal(err)
		}
		checkRaster(t, img, ref.Preview)
	})
	t.Run("thumbnail", func(t *testing.T) {
		rewind(t)
		var img image.Image
		var err error
		if ref.Hint == "" {
			img, err = cameraraw.DecodeThumbnail(f)
		} else {
			img, err = cameraraw.DecodeThumbnailFormat(t.Context(), f, ref.Hint, 0, 0)
		}
		if err != nil {
			t.Fatal(err)
		}
		checkRaster(t, img, ref.Thumbnail)
	})
}

func TestCameraReferenceD2H(t *testing.T) {
	raw := testfixture.ReadGzip(t, filepath.Join(referenceDir, "nikon-d2h.nef.gz"), 3236017)
	for _, ref := range readReferences(t) {
		if ref.File == "sample.nef" {
			checkCameraReference(t, bytes.NewReader(raw), ref)
			t.Run("mirrored-orientation", func(t *testing.T) {
				// ExifTool -v3 reports the big-endian IFD0 Orientation SHORT at 0x7e.
				// Alter only that field; both independent stored-pixel hashes still apply.
				if !bytes.Equal(raw[0x7e:0x80], []byte{0, 1}) {
					t.Fatal("unexpected D2H orientation field")
				}
				raw[0x7f] = 2
				ref.Orientation = 2
				checkCameraReference(t, bytes.NewReader(raw), ref)
			})
			return
		}
	}
	t.Fatal("missing Nikon D2H reference")
}

func TestCameraReferenceCorpus(t *testing.T) {
	dir := os.Getenv("PICSETGO_RAW_CORPUS")
	if dir == "" {
		t.Skip("set PICSETGO_RAW_CORPUS to the downloaded RAW originals")
	}
	for _, ref := range readReferences(t) {
		t.Run(ref.File, func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, ref.File))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			h := sha256.New()
			if _, err := io.Copy(h, f); err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", h.Sum(nil)); got != ref.SHA256 {
				t.Fatalf("original SHA-256 %s, want %s", got, ref.SHA256)
			}
			checkCameraReference(t, f, ref)
			if ref.File == "sample.rw2" {
				t.Run("conflicting-orientations", func(t *testing.T) {
					// The LX7 writes independent outer and preview-EXIF orientations.
					// Set the outer IFD0 value to 6 while the JPEG retains orientation 1.
					data, err := os.ReadFile(f.Name())
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(data[0x1a2:0x1a4], []byte{1, 0}) {
						t.Fatal("unexpected LX7 orientation field")
					}
					data[0x1a2] = 6
					img, err := cameraraw.DecodeContext(t.Context(), bytes.NewReader(data))
					if err != nil {
						t.Fatal(err)
					}
					if img.Meta["orientation"] != 6 || img.Meta["previewOrientation"] != 1 {
						t.Errorf("orientation %v, previewOrientation %v", img.Meta["orientation"], img.Meta["previewOrientation"])
					}
					checkRaster(t, img, ref.Preview)
				})
			}
		})
	}
}
