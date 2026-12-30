package openraster

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

type fixtureMember struct {
	name string
	data []byte
}

func makeFixture(t *testing.T, stack string, extras ...fixtureMember) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	// Put mimetype after stack.xml and compress it to exercise repacked input.
	entries := append([]fixtureMember{{"stack.xml", []byte(stack)}, {"mimetype", []byte("image/openraster")}}, extras...)
	for _, entry := range entries {
		w, err := z.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pngFixture(t *testing.T, w, h int, pixel color.NRGBA64) []byte {
	t.Helper()
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA64(x, y, pixel)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLayeredRoundTrip(t *testing.T) {
	red := color.NRGBA64{R: 0xfedc, A: 0xcdef}
	blue := color.NRGBA64{B: 0xfedc, A: 0x789a}
	const stack = `<image name="Ölbild &amp; Skizze" w="3" h="2" xres="96" yres="120" version="0.0.6">
  <stack>
    <stack name="Wet paint" opacity="0.6" isolation="isolate" composite-op="svg:multiply">
      <layer name="Shadows" src="data/shadows.png" x="-2" y="1" opacity="0.75" visibility="hidden" edit-locked="true" selected="true"/>
    </stack>
    <layer name="Base" src="base.png"/>
  </stack>
</image>`
	data := makeFixture(t, stack, fixtureMember{"base.png", pngFixture(t, 3, 2, red)},
		fixtureMember{"data/shadows.png", pngFixture(t, 4, 1, blue)},
		fixtureMember{"mergedimage.png", pngFixture(t, 3, 2, red)})
	collection, err := picsetgo.OpenCollectionBytes(data)
	if err != nil || collection.Len() < 2 {
		t.Fatalf("collection: %v", err)
	}
	selected, err := collection.Decode(1)
	if err != nil || selected.Bounds().Dx() != 4 {
		t.Fatal(selected, err)
	}
	img, err := picsetgo.DecodeReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(1, 1); got != red {
		t.Fatalf("saved canvas pixel = %v, want %v", got, red)
	}
	for i := range 2 {
		doc, ok := img.Hardware.(*Document)
		if !ok || doc.Name != "Ölbild & Skizze" || doc.XRes != 96 || doc.YRes != 120 || len(doc.Layers) != 2 {
			t.Fatalf("round %d document = %+v", i, doc)
		}
		group := doc.Layers[0]
		if group.Name != "Wet paint" || group.CompositeOp != "svg:multiply" || group.Opacity != 0.6 ||
			group.Isolation != "isolate" || len(group.Layers) != 1 {
			t.Fatalf("round %d group = %+v", i, group)
		}
		layer := group.Layers[0]
		if layer.Name != "Shadows" || layer.Offset != image.Pt(-2, 1) || layer.Opacity != 0.75 ||
			!layer.Hidden || !layer.EditLocked || !layer.Selected || layer.Image.At(0, 0) != blue ||
			doc.Layers[1].Name != "Base" || doc.Layers[1].Opacity != 1 {
			t.Fatalf("round %d layers = %+v / %+v", i, layer, doc.Layers[1])
		}
		encoded, err := picsetgo.EncodeBytes(img, "openraster", nil)
		if err != nil {
			t.Fatal(err)
		}
		img, err = picsetgo.Decode(encoded)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestReconstructLegacyCanvas(t *testing.T) {
	const stack = `<image w="3" h="2"><stack>
  <stack opacity="0.5"><layer src="red.png" x="-1"/></stack>
  <layer src="blue.png" x="1"/>
</stack></image>`
	data := makeFixture(t, stack, fixtureMember{"red.png", pngFixture(t, 3, 1, color.NRGBA64{R: 0xffff, A: 0xffff})},
		fixtureMember{"blue.png", pngFixture(t, 2, 2, color.NRGBA64{B: 0xffff, A: 0xffff})})
	// This reader exposes only io.Reader to exercise registry byte matching.
	img, err := picsetgo.DecodeReader(struct{ io.Reader }{bytes.NewReader(data)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at   image.Point
		want color.RGBA64
	}{
		{image.Pt(0, 0), color.RGBA64{R: 0x8000, A: 0x8000}},
		{image.Pt(1, 0), color.RGBA64{R: 0x8000, B: 0x7fff, A: 0xffff}},
		{image.Pt(0, 1), color.RGBA64{}},
		{image.Pt(2, 1), color.RGBA64{B: 0xffff, A: 0xffff}},
	} {
		if got := img.At(tc.at.X, tc.at.Y); got != tc.want {
			t.Errorf("pixel %v = %v, want %v", tc.at, got, tc.want)
		}
	}
}

func TestReconstructGroupOpacity(t *testing.T) {
	red := fixtureMember{"red.png", pngFixture(t, 1, 1, color.NRGBA64{R: 0xffff, A: 0xffff})}
	blue := fixtureMember{"blue.png", pngFixture(t, 1, 1, color.NRGBA64{B: 0xffff, A: 0xffff})}
	const layers = `<layer src="red.png"/><layer src="blue.png"/>`
	for _, tc := range []struct {
		name, group string
		want        color.RGBA64
	}{
		{"auto", `<stack isolation="auto" opacity="0.5">` + layers + `</stack>`, color.RGBA64{R: 0x8000, B: 0x3fff, A: 0xbfff}},
		{"auto ignores group blend", `<stack isolation="auto" composite-op="svg:multiply" opacity="0.5">` + layers + `</stack>`, color.RGBA64{R: 0x8000, B: 0x3fff, A: 0xbfff}},
		{"nested auto", `<stack isolation="auto" opacity="0.5"><stack isolation="auto" opacity="0.5">` + layers + `</stack></stack>`, color.RGBA64{R: 0x4000, B: 0x2fff, A: 0x6fff}},
		{"auto containing isolated", `<stack isolation="auto" opacity="0.5"><stack isolation="isolate" opacity="0.5">` + layers + `</stack></stack>`, color.RGBA64{R: 0x4000, A: 0x4000}},
		{"isolated", `<stack isolation="isolate" opacity="0.5">` + layers + `</stack>`, color.RGBA64{R: 0x8000, A: 0x8000}},
		{"default", `<stack opacity="0.5">` + layers + `</stack>`, color.RGBA64{R: 0x8000, A: 0x8000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeFixture(t, `<image version="0.0.6" w="1" h="1"><stack>`+tc.group+`</stack></image>`, red, blue)
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tc.want {
				t.Errorf("overlapping layers = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExportPreservesPalettePrecision(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{
		color.RGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xffff}, // A 16-bit TIFF color map entry.
		color.NRGBA{R: 23, G: 45, B: 67, A: 1},
	})
	src.SetColorIndex(1, 0, 1)
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "openraster", nil)
	if err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for name, pixels := range map[string]image.Image{"merged": img.Image, "layer": img.Hardware.(*Document).Layers[0].Image} {
		for x, want := range []color.NRGBA64{
			{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xffff},
			{R: 23 * 257, G: 45 * 257, B: 67 * 257, A: 257},
		} {
			if got := pixels.At(x, 0); got != want {
				t.Errorf("%s pixel %d = %v, want %v", name, x, got, want)
			}
		}
	}
}

func TestUnsupportedLayerUsesSavedCanvas(t *testing.T) {
	data := makeFixture(t, `<image w="1" h="1"><stack><text>vector text</text></stack></image>`,
		fixtureMember{"mergedimage.png", pngFixture(t, 1, 1, color.NRGBA64{A: 0xffff})})
	img, err := picsetgo.Decode(data)
	if err != nil || img.Hardware != nil || len(img.Warnings) == 0 ||
		color.NRGBA64Model.Convert(img.At(0, 0)) != (color.NRGBA64{A: 0xffff}) {
		t.Fatalf("canvas fallback: %v, %v", img, err)
	}
	if _, err := picsetgo.EncodeBytes(img, "openraster", nil); err == nil {
		t.Fatal("export unexpectedly discarded unsupported editable content")
	}
}

func TestOpenRasterInvalidLayerSource(t *testing.T) {
	data := makeFixture(t, `<image w="1" h="1"><stack><layer src="../x.png"/></stack></image>`,
		fixtureMember{"../x.png", pngFixture(t, 1, 1, color.NRGBA64{A: 0xffff})})
	_, err := picsetgo.Decode(data)
	var decodeErr *picsetgo.DecodeError
	if !errors.As(err, &decodeErr) || decodeErr.Format != "openraster" || !strings.Contains(err.Error(), "missing OpenRaster layer source") {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestClippedLayerMatchesDrawMask(t *testing.T) {
	r := image.Rect(2, 3, 35, 18)
	src := image.NewNRGBA64(image.Rect(4, 6, 51, 26))
	base := image.NewRGBA64(r)
	for y := range src.Rect.Dy() {
		for x := range src.Rect.Dx() {
			src.SetNRGBA64(x+4, y+6, color.NRGBA64{uint16(997 * x), uint16(65535 - 37*y), 0x67ab, uint16((x % 9) * 8191)})
		}
	}
	for i := 0; i < len(base.Pix); i += 8 {
		copy(base.Pix[i:], []byte{21, 43, 35, 58, 33, 99, 193, 81})
	}
	bounds, origin := image.Rect(5, 6, 30, 18), image.Pt(10, 8)
	for _, opacity := range []float64{0, 0.00001, 0.31415, 0.99999, 1} {
		got, want := *base, *base
		got.Pix, want.Pix = bytes.Clone(base.Pix), bytes.Clone(base.Pix)
		drawLayer(&got, bounds, src, origin, opacity)
		mask := image.NewUniform(color.Alpha16{A: uint16(math.Round(opacity * 65535))})
		draw.DrawMask(&want, bounds, src, origin, mask, image.Point{}, draw.Over)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("different 16-bit composite at opacity %v", opacity)
		}
	}
}

func TestThumbnailFollowsLayers(t *testing.T) {
	const stack = `<image w="8" h="6"><stack><layer src="red.png"/></stack></image>`
	b := makeFixture(t, stack, fixtureMember{"red.png", pngFixture(t, 8, 6, color.NRGBA64{})}, fixtureMember{thumbnailName, pngFixture(t, 4, 3, color.NRGBA64{R: 0xfedc, A: 0xffff})})
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	entries := c.Entries()
	if len(entries) != 3 || entries[1].Kind != picsetgo.EntryLayer || entries[2].Kind != picsetgo.EntryPreview || entries[2].Name != "thumbnail" || entries[2].Height != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	if _, err := c.DecodeWithLimits(2, picsetgo.DecodeLimits{MaxPixels: 10}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatalf("expected pixel limit, got %v", err)
	}
	img, err := c.Decode(2)
	if err != nil || img.Bounds().Size() != image.Pt(4, 3) {
		t.Fatalf("thumbnail = %v, %v", img, err)
	}
}
