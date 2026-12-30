package picsetgo

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func TestPNGAndDataURLPreservePixels(t *testing.T) {
	rgba := image.NewNRGBA(image.Rect(3, 5, 5, 6))
	rgba.SetNRGBA(3, 5, color.NRGBA{R: 123, G: 45, B: 67, A: 128})
	rgba.SetNRGBA(4, 5, color.NRGBA{R: 98, G: 76, B: 54, A: 0})
	pal := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 64}})
	pal.SetColorIndex(1, 0, 1)
	deep := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	deep.SetNRGBA64(0, 0, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xdef0})
	for name, src := range map[string]image.Image{"nonzero origin and alpha": rgba, "palette": pal, "16 bit channels": deep} {
		t.Run(name, func(t *testing.T) {
			img := &Image{Image: src}
			encoded, err := EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			url, err := EncodeDataURL(img)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(url, "data:image/png;base64,") {
				t.Fatalf("invalid data URL: %q", url)
			}
			payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
			if err != nil || !bytes.Equal(payload, encoded) {
				t.Fatalf("data URL mismatch: %v", err)
			}
			decoded, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds().Size() != src.Bounds().Size() {
				t.Fatalf("bounds=%v", decoded.Bounds())
			}
			for y := 0; y < decoded.Bounds().Dy(); y++ {
				for x := 0; x < decoded.Bounds().Dx(); x++ {
					got := color.NRGBA64Model.Convert(decoded.At(x, y))
					want := color.NRGBA64Model.Convert(src.At(src.Bounds().Min.X+x, src.Bounds().Min.Y+y))
					if got != want {
						t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
		})
	}
}

func TestGIFAnimationFramesDelaysAndSourceOwnership(t *testing.T) {
	pal := color.Palette{color.NRGBA{}, color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	parent := image.NewPaletted(image.Rect(0, 0, 4, 2), pal)
	parent.SetColorIndex(0, 0, 1)
	parent.SetColorIndex(1, 0, 2)
	frame := parent.SubImage(image.Rect(0, 0, 2, 1)).(*image.Paletted) // stride exceeds width
	beforePixels := append([]byte(nil), parent.Pix...)
	beforePalette := append(color.Palette(nil), pal...)
	second := image.NewPaletted(image.Rect(0, 0, 2, 1), pal)
	second.SetColorIndex(0, 0, 2)
	second.SetColorIndex(1, 0, 1)
	img := &Image{Image: frame, Frames: []AnimationFrame{{Image: frame, Delay: 3}, {Image: nil, Delay: 99}, {Image: second, Delay: 0}, {Image: frame, Delay: -1}}}
	data, err := EncodeGIF(img)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.Delay, []int{3, 10, 10}) {
		t.Fatalf("delays=%v", decoded.Delay)
	}
	for i, wants := range [][]color.NRGBA{{{R: 255, A: 255}, {B: 255, A: 255}}, {{B: 255, A: 255}, {R: 255, A: 255}}, {{R: 255, A: 255}, {B: 255, A: 255}}} {
		for x, want := range wants {
			if got := color.NRGBAModel.Convert(decoded.Image[i].At(x, 0)); got != want {
				t.Fatalf("frame%d pixel%d=%v, want %v", i, x, got, want)
			}
		}
	}
	if !bytes.Equal(parent.Pix, beforePixels) || !reflect.DeepEqual(pal, beforePalette) {
		t.Fatal("GIF export mutated source pixels or palette")
	}
	url, err := EncodeGIFDataURL(img)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/gif;base64,"))
	if err != nil || !strings.HasPrefix(url, "data:image/gif;base64,") || !bytes.Equal(data, payload) {
		t.Fatal("invalid GIF data URL")
	}
}

func TestGIFQuantizesDirectColorFrames(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	frame.SetNRGBA(0, 0, color.NRGBA{A: 255})
	frame.SetNRGBA(1, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	data, err := EncodeGIF(&Image{Image: frame, Frames: []AnimationFrame{{Image: frame, Delay: 7}}})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{{A: 255}, {R: 255, G: 255, B: 255, A: 255}} {
		if got := color.NRGBAModel.Convert(decoded.Image[0].At(x, 0)); got != want {
			t.Fatalf("pixel%d=%v want %v", x, got, want)
		}
	}
}

func TestGIFManyColorFramesKeepTransparency(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 258, 1))
	for x := 0; x < 257; x++ {
		frame.SetNRGBA(x, 0, color.NRGBA{R: uint8(x), G: uint8(x / 256), A: 255})
	}
	frame.SetNRGBA(257, 0, color.NRGBA{R: 90, G: 180, B: 240})
	original := bytes.Clone(frame.Pix)
	data, err := EncodeGIF(&Image{Image: frame, Frames: []AnimationFrame{{Image: frame, Delay: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 258; x++ {
		_, _, _, alpha := decoded.Image[0].At(x, 0).RGBA()
		want := uint32(65535)
		if x == 257 {
			want = 0
		}
		if alpha != want {
			t.Fatalf("pixel%d alpha=%d, want %d", x, alpha, want)
		}
	}
	if !bytes.Equal(frame.Pix, original) {
		t.Fatal("quantizing GIF changed source pixels")
	}
}

func TestGIFExactPaletteWith256ColorsIncludingTransparency(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 256, 1))
	for x := 0; x < 255; x++ {
		frame.SetNRGBA(x, 0, color.NRGBA{R: uint8(x + 1), G: 37, B: 69, A: 255})
	}
	frame.SetNRGBA(255, 0, color.NRGBA{R: 200, G: 150, B: 100})
	data, err := EncodeGIF(&Image{Image: frame, Frames: []AnimationFrame{{Image: frame, Delay: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 256; x++ {
		want := color.NRGBA{R: uint8(x + 1), G: 37, B: 69, A: 255}
		if x == 255 {
			want = color.NRGBA{}
		}
		if got := color.NRGBAModel.Convert(decoded.Image[0].At(x, 0)); got != want {
			t.Fatalf("pixel%d=%v, want %v", x, got, want)
		}
	}
}

func TestExportsRejectMissingImages(t *testing.T) {
	for _, img := range []*Image{nil, {}} {
		if !img.Bounds().Empty() {
			t.Fatal("missing image has nonempty bounds")
		}
		if b, err := EncodePNG(img); err == nil || len(b) != 0 {
			t.Fatal("PNG accepted nil image")
		}
		if b, err := EncodeGIF(img); err == nil || len(b) != 0 {
			t.Fatal("GIF accepted nil image")
		}
		if s, err := EncodeDataURL(img); err == nil || s != "" {
			t.Fatal("PNG data URL accepted nil image")
		}
		if s, err := EncodeGIFDataURL(img); err == nil || s != "" {
			t.Fatal("GIF data URL accepted nil image")
		}
	}
	img := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1)), Frames: []AnimationFrame{{}}}
	if _, err := EncodeGIF(img); err == nil {
		t.Fatal("accepted animation with no usable frame")
	}
	img.Frames = []AnimationFrame{{Image: image.NewGray(image.Rect(0, 0, 1, 1))}, {Image: image.NewGray(image.Rect(0, 0, 2, 2))}}
	if _, err := EncodeGIF(img); err == nil {
		t.Fatal("accepted frame larger than GIF canvas")
	}
}

func TestPNG16MatchesStandardEncoder(t *testing.T) {
	base := image.NewNRGBA64(image.Rect(-7, 2, 45, 37))
	rect := base.Rect.Inset(3)
	src := base.SubImage(rect).(*image.NRGBA64)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			src.SetNRGBA64(x, y, color.NRGBA64{R: uint16(x * 801), G: uint16(y * 2231), B: uint16(x * y * 131), A: 65535})
		}
	}
	rgba := &image.RGBA64{Pix: src.Pix, Stride: src.Stride, Rect: rect}
	for _, opaque := range []bool{true, false} {
		if !opaque {
			src.SetNRGBA64(2, 9, color.NRGBA64{R: 0x1234, B: 0x4567, A: 0x7879})
			src.SetNRGBA64(7, 8, color.NRGBA64{G: 0xabcd})
		}
		before := bytes.Clone(base.Pix)
		for _, img := range []image.Image{src, rgba} {
			for _, level := range []png.CompressionLevel{png.DefaultCompression, png.BestSpeed, png.BestCompression, png.NoCompression} {
				var want bytes.Buffer
				enc := png.Encoder{CompressionLevel: level}
				if err := enc.Encode(&want, img); err != nil {
					t.Fatal(err)
				}
				got, err := EncodeBytes(&Image{Image: img}, "png", &EncodeOptions{FormatOptions: &PNGOptions{CompressionLevel: level}})
				if err != nil || !bytes.Equal(got, want.Bytes()) || !bytes.Equal(before, base.Pix) {
					t.Fatalf("%T opaque=%t level=%d: output or source changed: %v", img, opaque, level, err)
				}
			}
		}
	}
}

func TestPNG16AlphaMultiChunk(t *testing.T) {
	// Incompressible rows span several IDATs and exercise all low bits.
	src := image.NewNRGBA64(image.Rect(0, 0, 131, 97))
	rng := rand.New(rand.NewPCG(1234, 5678))
	for i := range src.Pix {
		src.Pix[i] = byte(rng.Uint32())
	}
	img := &Image{Image: src}
	for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression} {
		var want bytes.Buffer
		enc := png.Encoder{CompressionLevel: level}
		if err := enc.Encode(&want, src); err != nil {
			t.Fatal(err)
		}
		data, err := EncodeBytes(img, "png", &EncodeOptions{FormatOptions: &PNGOptions{CompressionLevel: level}})
		if err != nil || !bytes.Equal(data, want.Bytes()) {
			t.Fatalf("level %v: encoded bytes differ: %v", level, err)
		}
	}
}

func TestGIFStillExactAndTransparent(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-5, 3, 7, 9))
	src.SetNRGBA(1, 4, color.NRGBA{R: 71, G: 83, B: 179, A: 255})
	b, err := EncodeGIF(&Image{Image: src})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	p := decoded.Image[0]
	if len(p.Palette) != 2 || color.NRGBAModel.Convert(p.At(6, 1)) != src.At(1, 4) {
		t.Fatal("lost exact palette")
	}
	if _, _, _, a := p.At(0, 0).RGBA(); a != 0 {
		t.Fatal("lost transparency")
	}
}

func TestGIFCropOpaqueSnapshots(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for i := 3; i < len(a.Pix); i += 4 {
		a.Pix[i] = 255
	}
	b := image.NewNRGBA(a.Rect)
	copy(b.Pix, a.Pix)
	b.SetNRGBA(9, 8, color.NRGBA{R: 255, A: 255})
	data, err := EncodeGIF(&Image{Format: "png", Image: a, Frames: []AnimationFrame{{a, 3}, {b, 5}, {b, 7}}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 || g.Image[1].Rect != image.Rect(9, 8, 10, 9) || g.Image[2].Rect.Size() != image.Pt(1, 1) || !reflect.DeepEqual(g.Delay, []int{3, 5, 7}) || g.Disposal[0] == gif.DisposalPrevious {
		t.Fatal("invalid delta playback")
	}
}

func TestGIFCropLocalPalette(t *testing.T) {
	pal := make(color.Palette, 256)
	for i := range pal {
		pal[i] = color.RGBA{R: byte(i), A: 255}
	}
	a := image.NewPaletted(image.Rect(0, 0, 20, 20), pal)
	b := image.NewPaletted(a.Rect, append(color.Palette(nil), pal...))
	for i := range a.Pix {
		a.Pix[i], b.Pix[i] = 255, 255
	}
	b.Palette[1] = color.RGBA{G: 255, A: 255}
	b.SetColorIndex(9, 8, 1)
	b.SetColorIndex(9, 9, 2)
	data, err := EncodeGIF(&Image{Image: a, Frames: []AnimationFrame{{a, 3}, {b, 5}}})
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	delta := g.Image[1]
	if delta.Rect != image.Rect(9, 8, 10, 10) || len(delta.Palette) != 4 || len(b.Palette) != 256 {
		t.Fatalf("delta %v, palette %d, GIF size %d", delta.Rect, len(delta.Palette), len(data))
	}
	for y := 8; y <= 9; y++ {
		if delta.At(9, y) != b.At(9, y) {
			t.Fatalf("changed pixel at (9, %d)", y)
		}
	}
	t.Logf("GIF size %d", len(data))
}

func TestPNG8StridedRows(t *testing.T) {
	base := image.NewNRGBA(image.Rect(-5, -6, 297, 253))
	rng := rand.New(rand.NewPCG(1234, 5678))
	for i := range base.Pix {
		base.Pix[i] = byte(rng.Uint32())
	}
	src := base.SubImage(image.Rect(3, 5, 280, 244)).(*image.NRGBA)
	for _, opaque := range []bool{false, true} {
		if opaque {
			for i := 3; i < len(base.Pix); i += 4 {
				base.Pix[i] = 255
			}
		}
		before := bytes.Clone(base.Pix)
		for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression} {
			var want bytes.Buffer
			enc := png.Encoder{CompressionLevel: level}
			if err := enc.Encode(&want, src); err != nil {
				t.Fatal(err)
			}
			got, err := EncodeBytes(&Image{Image: src}, "png", &EncodeOptions{FormatOptions: &PNGOptions{CompressionLevel: level}})
			if err != nil || !bytes.Equal(got, want.Bytes()) || !bytes.Equal(base.Pix, before) {
				t.Fatalf("opaque=%t level=%d: PNG or source changed: %v", opaque, level, err)
			}
		}
	}
}

func TestStridedGIFMatchesGenericSampling(t *testing.T) {
	base := image.NewNRGBA(image.Rect(-7, 1, 132, 88))
	src := base.SubImage(image.Rect(3, 5, 111, 85)).(*image.NRGBA)
	for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
		for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
			src.SetNRGBA(x, y, color.NRGBA{byte(x * 3), byte(y * 2), byte(x * y), 255})
		}
	}
	for _, alpha := range []byte{255, 0, 119} {
		src.SetNRGBA(21, 8, color.NRGBA{49, 17, 31, alpha})
		direct, err := EncodeGIF(&Image{Image: src})
		if err != nil {
			t.Fatal(err)
		}
		generic, err := EncodeGIF(&Image{Image: struct{ image.Image }{src}})
		if err != nil || !bytes.Equal(direct, generic) {
			t.Fatalf("alpha %d changed the GIF palette or samples: %v", alpha, err)
		}
	}
}
