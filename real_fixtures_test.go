package picsetgo_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/dds"
)

// These are unmodified third-party files, not fixtures built by our codecs.
// Sources, licenses and independent reference generation are in
// testimgs/regression/README.md. All runtime checks work without a network.
func TestRealImageFileRegressions(t *testing.T) {
	for _, tc := range []struct {
		file, reference, sha, format, variant string
		width, height, colors, warnings       int
		dxgi                                  uint32
		rgbDelta                              int
	}{
		{"amiga/makelink.info", "amiga/makelink.normal.png", "654b8ab460f9d7f3ea335d7ed68619073d51362fd4a6d35ef05f7ea56ac5437c", "amigaicon", "newicon", 16, 15, 3, 0, 0, 0},
		{"amiga/copying.info", "amiga/copying.normal.png", "a0ade785f4bb1efda9f0653788e8c411657093471f4cb23df5fdce32247e9e0b", "amigaicon", "newicon", 18, 30, 4, 0, 0, 0},
		{"amiga/moving.info", "amiga/moving.normal.png", "6b82560e64670fb79a14c755f61755d5d7e3685c36209d2541cfdbf85fc75a3e", "amigaicon", "glowicon", 21, 30, 9, 0, 0, 0},
		{"amiga/iconify.info", "amiga/iconify.normal.png", "9068825cc7222d436c734734116dac5e491fda18ffad63ad8d04d68ac86bcfdf", "amigaicon", "glowicon", 40, 40, 7, 0, 0, 0},
		{"dds/bc1-srgb.dds", "dds/bc1-srgb.reference.png", "aa517122736913849acf33f8da64ebe901acad30f87f58f1e243ffe40b319be3", "dds", "", 256, 256, 0, 1, 72, 1},
		{"dds/bc2-unorm.dds", "dds/bc2-unorm.reference.png", "8b9e839c7cbdb29d5c7d0eb8d9d807ca1a08f6608744c92bca3871067dbdb345", "dds", "", 256, 256, 0, 1, 74, 1},
		{"dds/bc3-srgb.dds", "dds/bc3-srgb.reference.png", "3b45e6e88025fff49797eb21f2c36f6ce5b98d0d47ec9161159de3d03324f650", "dds", "", 256, 256, 0, 1, 78, 1},
		{"dds/legacy-dxt5.dds", "dds/legacy-dxt5.reference.png", "7336bb02a3193f9d4b1f6c8b431d64697d60d52c0b452603d8ef0250e7386402", "dds", "", 256, 256, 0, 0, 0, 1},
	} {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("testimgs", "regression", tc.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(data)
			if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != tc.sha {
				t.Fatalf("third-party fixture changed: SHA256=%s", got)
			}
			refFile, err := os.Open(filepath.Join("testimgs", "regression", tc.reference))
			if err != nil {
				t.Fatal(err)
			}
			defer refFile.Close()
			reference, err := png.Decode(refFile)
			if err != nil {
				t.Fatal(err)
			}
			for _, decode := range []struct {
				name string
				run  func() (*picsetgo.Image, error)
			}{
				{"bytes", func() (*picsetgo.Image, error) { return picsetgo.Decode(data) }},
				{"reader", func() (*picsetgo.Image, error) { return picsetgo.DecodeReader(bytes.NewReader(data)) }},
				{"file", func() (*picsetgo.Image, error) { return picsetgo.DecodeFile(path) }},
			} {
				t.Run(decode.name, func(t *testing.T) {
					img, err := decode.run()
					if err != nil {
						t.Fatal(err)
					}
					if img.Format != tc.format || img.Bounds() != image.Rect(0, 0, tc.width, tc.height) || len(img.Frames) != 0 || len(img.Warnings) != tc.warnings {
						t.Fatalf("image=%+v", img)
					}
					if tc.variant != "" && (img.Meta["variant"] != tc.variant || img.Meta["colors"] != tc.colors || img.Meta["imageCount"] != 2 || img.Meta["selectedImage"] != false) {
						t.Fatalf("metadata=%v", img.Meta)
					}
					if tc.dxgi != 0 && (img.Meta["header"] != "DX10" || img.Meta["dxgiFormat"] != tc.dxgi || img.Meta["mipmapCount"] != uint32(9) || !strings.Contains(img.Warnings[0], "mipmap")) {
						t.Fatalf("metadata=%v warnings=%v", img.Meta, img.Warnings)
					}
					assertRealPixels(t, img, reference, tc.rgbDelta)
					encoded, err := picsetgo.EncodePNG(img)
					if err != nil {
						t.Fatal(err)
					}
					out, err := png.Decode(bytes.NewReader(encoded))
					if err != nil {
						t.Fatal(err)
					}
					assertRealPixels(t, out, reference, tc.rgbDelta)
					// PNG export must preserve even hidden source RGB exactly.
					assertRealPixels(t, out, img, 0)
				})
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode modified source bytes")
			}
			if tc.dxgi != 0 {
				r := bytes.NewReader(data)
				cfg, err := dds.DecodeConfig(r)
				if err != nil || cfg.Width != tc.width || cfg.Height != tc.height || r.Len() != len(data)-148 {
					t.Fatalf("config=%v remaining=%d error=%v", cfg, r.Len(), err)
				}
			}
		})
	}
}

func assertRealPixels(t *testing.T, got, want image.Image, rgbDelta int) {
	t.Helper()
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds=%v want %v", got.Bounds(), want.Bounds())
	}
	for y := want.Bounds().Min.Y; y < want.Bounds().Max.Y; y++ {
		for x := want.Bounds().Min.X; x < want.Bounds().Max.X; x++ {
			a := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
			b := color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
			if a.A != b.A {
				t.Fatalf("pixel(%d,%d) alpha=%d want %d", x, y, a.A, b.A)
			}
			for channel, pair := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
				delta := int(pair[0]) - int(pair[1])
				if delta < 0 {
					delta = -delta
				}
				if delta > rgbDelta {
					t.Fatalf("pixel(%d,%d) channel%d=%v want %v (RGB tolerance %d)", x, y, channel, a, b, rgbDelta)
				}
			}
		}
	}
}

func TestRealIconSelectedStateFallback(t *testing.T) {
	for _, tc := range []struct {
		name, variant      string
		normalHeaderOffset int
		invalidValue       byte
		colors, warnings   int
	}{
		{"makelink", "newicon", 187, 'A', 3, 2}, {"copying", "newicon", 187, 'A', 4, 2},
		{"moving", "glowicon", 1172, 255, 9, 1}, {"iconify", "glowicon", 202, 255, 6, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testimgs", "regression", "amiga", tc.name+".info"))
			if err != nil {
				t.Fatal(err)
			}
			// The offsets are independently recorded from the original files.
			// Invalidate the normal state's transparency header. For GlowIcon
			// its palette remains intact for the real selected image to inherit.
			data[tc.normalHeaderOffset] = tc.invalidValue
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["variant"] != tc.variant || img.Meta["selectedImage"] != true || img.Meta["colors"] != tc.colors || len(img.Frames) != 0 || len(img.Warnings) != tc.warnings {
				t.Fatalf("image=%+v", img)
			}
			f, err := os.Open(filepath.Join("testimgs", "regression", "amiga", tc.name+".selected.png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			want, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			assertRealPixels(t, img, want, 0)
		})
	}
}

func TestRealIncompleteDX10HeaderIsRejected(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testimgs", "regression", "dds", "invalid-dx10-bc1.dds"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != "bd95e2ba7a87d79e94487c6744a3217f833f63b9dd49afba786c9595cbe2b310" {
		t.Fatalf("fixture SHA256=%s", got)
	}
	// Pillow's real fixture has zero resourceDimension and arraySize. It is
	// intentionally kept unchanged to exercise the recognized-format error.
	img, err := picsetgo.Decode(data)
	if img != nil || err == nil || !strings.Contains(err.Error(), "resource dimension") {
		t.Fatalf("image=%v error=%v", img, err)
	}
	if _, err := dds.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("config accepted incomplete DX10 resource fields")
	}
}
