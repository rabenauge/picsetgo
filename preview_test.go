package picsetgo_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	p "github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/jpeg2000"
	"github.com/rabenauge/picsetgo/formats/tex0"
)

func previewFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/preview/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestPreviewLimits(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 20, 10))); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if format, ok := p.MatchSignature(data[:16]); !ok || format != "png" {
		t.Fatal(format, ok)
	}
	for _, bad := range [][]byte{make([]byte, 128), []byte("FORM\x00\x00\x00\x048SVX"), []byte("#1;2;100;0;0")} {
		if f, ok := p.MatchSignature(bad); ok {
			t.Fatal(f)
		}
	}
	info, err := p.Identify(data[:33])
	if err != nil || info.Format != "png" || info.Width != 20 || info.Height != 10 || info.MimeType != "image/png" {
		t.Fatal(info, err)
	}
	for _, limits := range []p.DecodeLimits{{MaxWidth: 19}, {MaxHeight: 9}, {MaxPixels: 199}, {MaxDecodedBytes: 799}} {
		if _, err := p.DecodeWithLimits(data[:33], limits); !errors.Is(err, p.ErrDecodeLimit) {
			t.Fatal(limits, err)
		}
	}
	if _, err := p.DecodePreview(t.Context(), bytes.NewReader(data), p.PreviewOptions{MaxInputBytes: int64(len(data) - 1)}); !errors.Is(err, p.ErrInputTooLarge) {
		t.Fatal(err)
	}
	im, err := p.DecodePreview(t.Context(), bytes.NewReader(data), p.PreviewOptions{MaxWidth: 15, MaxHeight: 3, MaxInputBytes: int64(len(data))})
	if err != nil || im.Bounds().Size() != image.Pt(6, 3) {
		t.Fatal(im, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.DecodePreviewBytes(ctx, data, p.PreviewOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestPreviewCompanions(t *testing.T) {
	for _, tc := range []struct{ name, palette, ext string }{{"red.gvr", "red.GVP", ".gvp"}, {"green.tex0", "green.plt0", ".plt0"}, {"blue.pvr", "blue.pvp", ".pvp"}} {
		b := previewFixture(t, tc.name)
		_, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{})
		var missing *p.CompanionRequiredError
		if !errors.As(err, &missing) || missing.Extension != tc.ext || missing.Kind != "palette" {
			t.Fatal(err)
		}
		if tc.ext == ".plt0" && !errors.Is(err, tex0.ErrPaletteRequired) {
			t.Fatal(err)
		}
		pal := append(previewFixture(t, tc.palette), 1, 2, 3)
		if p.RegisteredPaletteExtensions()[filepath.Ext(tc.name)] != tc.ext {
			t.Fatal("missing palette extension", tc.name)
		}
		im, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{MaxWidth: 4, MaxHeight: 4, Palette: pal})
		if err != nil || im.Bounds().Size() != image.Pt(4, 4) {
			t.Fatal(im, err)
		}
		if _, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{MaxPixels: 63, Palette: pal}); !errors.Is(err, p.ErrDecodeLimit) {
			t.Fatal(err)
		}
		if _, err := p.DecodeWithPalette(b, pal); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DecodeWithPalette(b, pal[:7]); err == nil {
			t.Fatal("short palette")
		}
	}
}
func TestPreviewJPEG2000(t *testing.T) {
	for _, name := range []string{"green.jp2", "green.j2k", "rgb.j2k", "rgb.jp2"} {
		b := previewFixture(t, name)
		want := color.NRGBA{32, 192, 128, 255}
		// The FFmpeg fixtures contain Y=134, Cb=124, Cr=62. Full-range
		// sYCC conversion differs from FFmpeg's video-range default.
		if name == "green.jp2" || name == "green.j2k" {
			want = color.NRGBA{41, 183, 127, 255}
		}
		if name == "rgb.j2k" {
			want = color.NRGBA{128, 32, 192, 255}
		}
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				im, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{})
				if err != nil {
					t.Error(name, err)
					return
				}
				for y := range im.Bounds().Dy() {
					for x := range im.Bounds().Dx() {
						c := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
						close := func(a, b byte) bool { return int(max(a, b))-int(min(a, b)) <= 3 }
						if !close(c.R, want.R) || !close(c.G, want.G) || !close(c.B, want.B) || c.A != 255 {
							t.Errorf("%s at %d,%d = %v", name, x, y, c)
							return
						}
					}
				}
			})
		}
		wg.Wait()
	}
	b := previewFixture(t, "green.j2k")
	for _, space := range []jpeg2000.ColorSpace{jpeg2000.RGB, jpeg2000.YCbCr} {
		im, err := jpeg2000.DecodeCodestream(b, space)
		if err != nil {
			t.Fatal(err)
		}
		c := color.NRGBAModel.Convert(im.At(0, 0)).(color.NRGBA)
		if (c.R > 100) != (space == jpeg2000.RGB) {
			t.Fatal(space, c)
		}
	}
}

func TestStoredPreviewSelection(t *testing.T) {
	raw := previewFixture(t, "two-previews.nef")
	for _, tc := range []struct {
		edge int
		want image.Point
	}{{1, image.Pt(1, 1)}, {3, image.Pt(3, 2)}} {
		im, err := p.DecodePreviewBytes(t.Context(), raw, p.PreviewOptions{MaxWidth: tc.edge, MaxHeight: tc.edge})
		if err != nil || im.Bounds().Size() != tc.want {
			t.Fatal(tc, err)
		}
		if tc.edge == 1 && color.NRGBAModel.Convert(im.At(0, 0)).(color.NRGBA).R > 200 {
			t.Fatal("resized the large red frame instead of using the thumbnail")
		}
	}
	psd := previewFixture(t, "large-canvas.psd")
	if _, err := p.DecodePreviewBytes(t.Context(), psd, p.PreviewOptions{MaxPixels: 511}); !errors.Is(err, p.ErrDecodeLimit) {
		t.Fatal(err)
	}
	im, err := p.DecodePreviewBytes(t.Context(), psd, p.PreviewOptions{MaxWidth: 8, MaxHeight: 8})
	if err != nil || im.Bounds().Size() != image.Pt(8, 4) || len(im.Warnings) == 0 {
		t.Fatal(im, err)
	}
	eps := []byte("%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 300 400\n%%EndComments\n%%BeginPreview: 1 1 1 1\n% ff\n%%EndPreview\ninvalid PostScript")
	im, err = p.DecodePreviewBytes(t.Context(), eps, p.PreviewOptions{})
	if err != nil || im.Format != "eps" || im.Bounds().Size() != image.Pt(1, 1) {
		t.Fatal(im, err)
	}
}

func TestDecodedStorageLimits(t *testing.T) {
	check := func(t *testing.T, b []byte, n int, still bool) {
		t.Helper()
		full, err := p.DecodeWithLimits(b, p.DecodeLimits{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.DecodeWithLimits(b, p.DecodeLimits{MaxDecodedBytes: n}); !errors.Is(err, p.ErrDecodeLimit) {
			t.Errorf("%s full at %d bytes: %v", full.Format, n, err)
		}
		im, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{FullSize: true, MaxDecodedBytes: n})
		if still {
			if err != nil || len(im.Frames) != 0 || im.Bounds() != full.Bounds() {
				t.Errorf("%s first frame: %v", full.Format, err)
			}
		} else if !errors.Is(err, p.ErrDecodeLimit) {
			t.Errorf("%s preview at %d bytes: %v", full.Format, n, err)
		}
	}
	for _, tc := range []struct {
		name   string
		budget int
		still  bool
	}{
		{"testimgs/openexr/grad_float_piz.exr", 71*40*16 - 1, false},
		{"formats/jpegxr/testdata/rgbafloat-interleaved.jxr", 19*13*16 - 1, false},
		{"testdata/preview/two-previews.nef", 60, false},
		{"testimgs/iff/Tie.iff", 352 * 290 * 4, true},
		{"internal/heif/testdata/opaque.avif", 3 * 2 * 4, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := os.ReadFile(tc.name)
			if err != nil {
				t.Fatal(err)
			}
			check(t, b, tc.budget, tc.still)
		})
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 4096)), nil); err != nil {
		t.Fatal(err)
	}
	check(t, buf.Bytes(), 32767, false)
	if _, err := p.DecodeWithLimits(buf.Bytes(), p.DecodeLimits{MaxDecodedBytes: 32768}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	g := &gif.GIF{}
	for range 16 {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 64, 64), color.Palette{color.Black, color.White}))
		g.Delay = append(g.Delay, 1)
	}
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	check(t, buf.Bytes(), 65535, true)
	if _, err := p.DecodeWithLimits(buf.Bytes(), p.DecodeLimits{MaxDecodedBytes: 65536}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 512, 512))); err != nil {
		t.Fatal(err)
	}
	var ora bytes.Buffer
	z := zip.NewWriter(&ora)
	for _, file := range []struct{ name, content string }{{"mimetype", "image/openraster"}, {"stack.xml", "<image w=\"1\" h=\"1\"><stack><layer src=\"data/image.png\"/></stack></image>"}, {"data/image.png", buf.String()}} {
		w, err := z.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(file.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	check(t, ora.Bytes(), 8, false)
	if _, err := p.DecodeWithLimits(ora.Bytes(), p.DecodeLimits{MaxPixels: 1}); !errors.Is(err, p.ErrDecodeLimit) {
		t.Errorf("oversized layer: %v", err)
	}
	// A valid header with a broken pixel stream still identifies the ICNS candidate.
	icns := make([]byte, 16)
	copy(icns, "icns")
	copy(icns[8:], "ic09")
	icns = append(icns, buf.Bytes()[:33]...)
	binary.BigEndian.PutUint32(icns[4:], uint32(len(icns)))
	binary.BigEndian.PutUint32(icns[12:], uint32(len(icns)-8))
	if info, err := p.Identify(icns); err != nil || info.Width != 512 {
		t.Errorf("ICNS header: %v %v", info, err)
	}
	if _, err := p.DecodeWithLimits(icns, p.DecodeLimits{MaxDecodedBytes: 1}); !errors.Is(err, p.ErrDecodeLimit) {
		t.Errorf("ICNS preflight: %v", err)
	}
}

func TestTolerantGIFPreview(t *testing.T) {
	b, err := os.ReadFile("testimgs/gif/BYTELOCK.GIF")
	if err != nil {
		t.Fatal(err)
	}
	im, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{})
	if err != nil || len(im.Warnings) == 0 || len(im.Frames) != 0 {
		t.Fatalf("trailing data preview: %v", err)
	}
}

func TestRawScreensWithCompressedDEGASPrefix(t *testing.T) {
	for size, want := range map[int]string{6912: "zxspectrum-scr", 9000: "artstudio", 9001: "artstudio"} {
		b := make([]byte, size)
		b[0] = 0x80
		info, err := p.Identify(b)
		if err != nil || info.Format != want {
			t.Errorf("%d: %v %v", size, info, err)
		}
		if im, err := p.DecodePreviewBytes(t.Context(), b, p.PreviewOptions{}); err != nil || im.Format != want {
			t.Errorf("%d: %v %v", size, im, err)
		}
	}
}

func TestReducedPreviewDimensionsAndLimits(t *testing.T) {
	const w, h = 777, 361
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{byte(x / 4), byte(y / 2), byte((x + y) / 5), 255})
		}
	}
	for _, format := range []string{"jpeg", "png", "webp"} {
		t.Run(format, func(t *testing.T) {
			data, err := p.EncodeBytes(&p.Image{Image: src}, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			o := p.PreviewOptions{MaxWidth: 79, MaxHeight: 45}
			got, err := p.DecodePreviewBytes(t.Context(), data, o)
			if err != nil || got.Bounds().Size() != image.Pt(79, 36) || got.Meta["width"] != w || got.Meta["height"] != h {
				t.Fatalf("preview %v, %v", got, err)
			}
			if format == "jpeg" {
				for y := range 36 {
					for x := range 79 {
						v := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
						want := src.NRGBAAt((2*x+1)*w/158, (2*y+1)*h/72)
						for _, diff := range []int{int(v.R) - int(want.R), int(v.G) - int(want.G), int(v.B) - int(want.B)} {
							if diff < -10 || diff > 10 {
								t.Fatalf("pixel (%d,%d) = %v want near %v", x, y, v, want)
							}
						}
					}
				}
			}
			o.MaxDecodedBytes = w*h*4 - 1
			if _, err := p.DecodePreviewBytes(t.Context(), data, o); !errors.Is(err, p.ErrDecodeLimit) {
				t.Fatalf("budget: %v", err)
			}
			o.MaxDecodedBytes = 0
			o.FullSize = true
			full, err := p.DecodePreviewBytes(t.Context(), data, o)
			if err != nil || full.Bounds() != src.Bounds() {
				t.Fatalf("full size: %v", err)
			}
		})
	}
}
