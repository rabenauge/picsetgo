package benchmarks

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/webp"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

const previewEdge = 128

type sample struct {
	name, format string
	size         image.Point
	frames       int

	// Use a checked-in file or generate the input with the encoder under test.
	read    func(testing.TB) []byte
	source  func(testing.TB) *picsetgo.Image
	options *picsetgo.EncodeOptions
}

var samples = []sample{
	{name: "jpeg-q85", format: "jpeg", size: image.Pt(570, 375), source: photo,
		options: &picsetgo.EncodeOptions{FormatOptions: &jpeg.Options{Quality: 85}}},
	{name: "jpeg-alpha-1080p", format: "jpeg", size: image.Pt(1920, 1080), source: alpha,
		options: &picsetgo.EncodeOptions{FormatOptions: &jpeg.Options{Quality: 85}}},
	{name: "jpeg-associated-1080p", format: "jpeg", size: image.Pt(1920, 1080), source: associated},
	{name: "openexr-photo", format: "openexr", size: image.Pt(570, 375), source: photo},
	{name: "jp2-photo", format: "jp2", size: image.Pt(570, 375), source: photo},
	{name: "j2k-photo", format: "j2k", size: image.Pt(570, 375), source: photo},
	{name: "tga-photo", format: "tga", size: image.Pt(570, 375), source: photo},
	{name: "png-photo", format: "png", size: image.Pt(570, 375), source: photo},
	{name: "webp-lossless", format: "webp", size: image.Pt(570, 375), source: photo},
	{name: "webp-lossless-fast", format: "webp", size: image.Pt(570, 375), source: photo,
		options: &picsetgo.EncodeOptions{FormatOptions: &webp.EncodeOptions{Fast: true}}},
	{name: "webp-lossless-low-memory", format: "webp", size: image.Pt(570, 375), source: photo,
		options: &picsetgo.EncodeOptions{FormatOptions: &webp.EncodeOptions{LowMemory: true}}},
	{name: "webp-q80", format: "webp", size: image.Pt(570, 375), source: photo,
		options: &picsetgo.EncodeOptions{FormatOptions: &webp.EncodeOptions{Quality: 80}}},
	{name: "png-alpha-1080p", format: "png", size: image.Pt(1920, 1080), source: alpha},
	{name: "png-16bit", format: "png", size: image.Pt(512, 384), source: highDepth},
	{name: "png-16bit-alpha", format: "png", size: image.Pt(512, 384), source: highDepthAlpha},
	{name: "tiff-16bit", format: "tiff", size: image.Pt(512, 384), source: highDepth},
	{name: "gif-photo", format: "gif", size: image.Pt(570, 375), frames: 1, source: photo},
	{name: "gif-local", format: "gif", size: image.Pt(256, 160), frames: 4, source: gifLocal},
	{name: "gif-animation", format: "gif", size: image.Pt(256, 160), frames: 4, source: animation},
	{name: "apng-animation", format: "apng", size: image.Pt(256, 160), frames: 4, source: animation},
	{name: "apng-local", format: "apng", size: image.Pt(256, 160), frames: 4, source: localChanges},
	{name: "webp-local", format: "webp", size: image.Pt(256, 160), frames: 4, source: localChanges},
	{name: "webp-animation", format: "webp", size: image.Pt(256, 160), frames: 4, source: animation},
	{name: "webp-animation-low-memory", format: "webp", size: image.Pt(256, 160), frames: 4, source: animation,
		options: &picsetgo.EncodeOptions{FormatOptions: &webp.EncodeOptions{LowMemory: true}}},
	{name: "cameraraw-nef", format: "cameraraw", size: image.Pt(570, 375), read: nikon},
	{name: "avif", format: "avif", size: image.Pt(512, 512), read: file("../heif/testdata/compressed512.avif")},
	{name: "dds-dxt5", format: "dds", size: image.Pt(256, 256), read: file("../../testimgs/regression/dds/legacy-dxt5.dds")},
	{name: "ilbm-24bit", format: "ilbm", size: image.Pt(455, 341), read: file("../../testimgs/iff/24.iff")},
	{name: "koala", format: "koala", size: image.Pt(320, 200), read: file("../../testimgs/koala/rabenauge.koa")},
}

func file(path string) func(testing.TB) []byte {
	return func(t testing.TB) []byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
}

func nikon(t testing.TB) []byte {
	return testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
}

func photo(t testing.TB) *picsetgo.Image {
	src, err := picsetgo.Decode(nikon(t))
	if err != nil {
		t.Fatal(err)
	}
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src.Image, src.Bounds().Min, draw.Src)
	return &picsetgo.Image{Image: dst}
}

func alpha(testing.TB) *picsetgo.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetNRGBA(x, y, color.NRGBA{R: byte(x), G: byte(y), B: byte(x ^ y), A: byte((x + y) / 8)})
		}
	}
	return &picsetgo.Image{Image: img}
}

func highDepth(testing.TB) *picsetgo.Image {
	img := image.NewNRGBA64(image.Rect(0, 0, 512, 384))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.SetNRGBA64(x, y, color.NRGBA64{R: uint16(x * 127), G: uint16(y * 171), B: uint16(x * y), A: 65535})
		}
	}
	return &picsetgo.Image{Image: img}
}

func highDepthAlpha(t testing.TB) *picsetgo.Image {
	src := highDepth(t)
	img := src.Image.(*image.NRGBA64)
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			c := img.NRGBA64At(x, y)
			c.A = uint16((x + y) * 73)
			img.SetNRGBA64(x, y, c)
		}
	}
	return src
}

func gifLocal(testing.TB) *picsetgo.Image {
	frames := make([]picsetgo.AnimationFrame, 4)
	for i := range frames {
		img := image.NewNRGBA(image.Rect(0, 0, 256, 160))
		draw.Draw(img, img.Rect, image.White, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(31, 51, 55, 75).Add(image.Pt(8*i, 0)), image.Black, image.Point{}, draw.Src)
		frames[i] = picsetgo.AnimationFrame{Image: img, Delay: 10}
	}
	return &picsetgo.Image{Image: frames[0].Image, Frames: frames}
}

func localChanges(testing.TB) *picsetgo.Image {
	frames := make([]picsetgo.AnimationFrame, 4)
	for i := range frames {
		img := image.NewNRGBA(image.Rect(0, 0, 256, 160))
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				img.SetNRGBA(x, y, color.NRGBA{R: byte(x), G: byte(y), B: byte(x ^ y), A: 255})
			}
		}
		r := image.Rect(31, 51, 55, 75).Add(image.Pt(8*i, 0))
		draw.Draw(img, r, image.Transparent, image.Point{}, draw.Src)
		frames[i] = picsetgo.AnimationFrame{Image: img, Delay: 10}
	}
	return &picsetgo.Image{Image: frames[0].Image, Frames: frames}
}

func animation(testing.TB) *picsetgo.Image {
	palette := color.Palette{color.Transparent, color.Black, color.White, color.RGBA{R: 255, A: 255}}
	frames := make([]picsetgo.AnimationFrame, 4)
	for i := range frames {
		img := image.NewPaletted(image.Rect(0, 0, 256, 160), palette)
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				img.SetColorIndex(x, y, byte(((x+7*i)/16+y/16)%len(palette)))
			}
		}
		frames[i] = picsetgo.AnimationFrame{Image: img, Delay: 10}
	}
	return &picsetgo.Image{Image: frames[0].Image, Frames: frames}
}

func (s sample) input(t testing.TB) []byte {
	if s.read != nil {
		return s.read(t)
	}
	data, err := picsetgo.EncodeBytes(s.source(t), s.format, s.options)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (s sample) decode(data []byte) (*picsetgo.Image, error) {
	if s.frames > 0 {
		return picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
	}
	return picsetgo.Decode(data)
}

var preview = picsetgo.PreviewOptions{MaxWidth: previewEdge, MaxHeight: previewEdge}

func TestSamples(t *testing.T) {
	for _, s := range samples {
		t.Run(s.name, func(t *testing.T) {
			data := s.input(t)
			img, err := s.decode(data)
			if err != nil {
				t.Fatal(err)
			}
			format := s.format
			if format == "apng" {
				format = "png"
			}
			if img.Format != format || img.Bounds().Size() != s.size || len(img.Frames) != s.frames {
				t.Fatalf("got %s %v with %d frames, want %s %v with %d frames", img.Format, img.Bounds().Size(), len(img.Frames), format, s.size, s.frames)
			}
			p, err := picsetgo.DecodePreviewBytes(t.Context(), data, preview)
			if err != nil {
				t.Fatal(err)
			}
			size := p.Bounds().Size()
			if min(size.X, size.Y) <= 0 || max(size.X, size.Y) != previewEdge || len(p.Frames) != 0 {
				t.Fatalf("unexpected preview %v with %d frames", size, len(p.Frames))
			}
		})
	}
}

func BenchmarkDecode(b *testing.B) {
	for _, s := range samples {
		b.Run(s.name, func(b *testing.B) {
			data := s.input(b)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := s.decode(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkEncode(b *testing.B) {
	for _, s := range samples {
		if s.source == nil {
			continue
		}
		b.Run(s.name, func(b *testing.B) {
			img := s.source(b)
			b.ReportAllocs()
			var total int64
			for b.Loop() {
				data, err := picsetgo.EncodeBytes(img, s.format, s.options)
				if err != nil {
					b.Fatal(err)
				}
				total += int64(len(data))
			}
			b.ReportMetric(float64(total)/float64(b.N), "encoded-B/op")
		})
	}
}

func BenchmarkPreview(b *testing.B) {
	for _, s := range samples {
		b.Run(s.name, func(b *testing.B) {
			data := s.input(b)
			ctx := b.Context()
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := picsetgo.DecodePreviewBytes(ctx, data, preview); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func associated(t testing.TB) *picsetgo.Image {
	src := alpha(t)
	pixels := image.NewRGBA(src.Bounds())
	draw.Draw(pixels, pixels.Rect, src.Image, pixels.Rect.Min, draw.Src)
	return &picsetgo.Image{Image: pixels}
}
