package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestExportANIMIndexedSnapshots(t *testing.T) {
	b := image.Rect(-5, 8, 60, 40)
	pal := color.Palette{color.RGBA{R: 194, A: 255}, color.RGBA{G: 129, A: 255}, color.Transparent}
	var frames []picsetgo.AnimationFrame
	for i, delay := range []int{10, 5, 12, 20} {
		source := image.NewPaletted(b, append(color.Palette(nil), pal...))
		if i > 1 {
			source.Palette[0] = color.NRGBA{B: 173, A: 255}
		}
		source.SetColorIndex(b.Min.X+i, b.Min.Y+2, 1)
		source.SetColorIndex(b.Min.X+7-i, b.Min.Y, 2)
		frames = append(frames, picsetgo.AnimationFrame{Image: source, Delay: delay})
	}
	annotations := []string{"odd", "", "odd", "\xff\x00"}
	src := &picsetgo.Image{Image: frames[0].Image, Frames: frames, Meta: map[string]any{
		"xAspect": 22, "yAspect": 31, "annotations": annotations,
	}}
	before := make([][]byte, len(frames))
	for i, f := range frames {
		before[i] = bytes.Clone(f.Image.(*image.Paletted).Pix)
	}
	data, err := picsetgo.EncodeBytes(src, "anim", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames})
	if err != nil {
		t.Fatal(err)
	}
	forms, err := animILBMForms(data)
	if err != nil || len(forms) != len(frames) || int(binary.BigEndian.Uint32(data[4:8])) != len(data)-8 {
		t.Fatalf("invalid outer FORM: %d frames, error %v", len(forms), err)
	}
	for i, form := range forms {
		chunks := exportChunks(t, form)
		h := chunks["ANHD"]
		if i > 0 {
			if _, duplicate := chunks["ANNO"]; duplicate {
				t.Fatalf("frame %d repeats the animation annotations", i)
			}
		}
		if i == 2 && len(chunks["CMAP"]) != 6 {
			t.Fatalf("delta CMAP includes transparent register: %x", chunks["CMAP"])
		}
		if len(h) != 40 || binary.BigEndian.Uint32(h[10:14]) != []uint32{0, 6, 9, 16}[i] ||
			binary.BigEndian.Uint32(h[14:18]) != []uint32{6, 3, 7, 12}[i] {
			t.Fatalf("frame %d ANHD %x", i, h)
		}
		if i == 0 {
			if h[0] != 0 || chunks["BODY"] == nil || chunks["BMHD"][8] != 2 {
				t.Fatalf("invalid initial keyframe")
			}
		} else if h[0] != 5 || h[18] != 0 || chunks["DLTA"] == nil {
			t.Fatalf("frame %d lacks a double-buffered ANIM-5 delta", i)
		}
	}
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["xAspect"] != 22 || got.Meta["yAspect"] != 31 {
		t.Errorf("round-trip pixel aspect = %v:%v, want 22:31", got.Meta["xAspect"], got.Meta["yAspect"])
	}
	if comments, _ := got.Meta["annotations"].([]string); !slices.Equal(comments, annotations) {
		t.Errorf("round-trip annotations = %q, want %q", comments, annotations)
	}
	for i, f := range frames {
		if got.Frames[i].Delay != f.Delay || !bytes.Equal(before[i], f.Image.(*image.Paletted).Pix) {
			t.Fatalf("frame %d delay %d, source pixels changed=%v", i, got.Frames[i].Delay, !bytes.Equal(before[i], f.Image.(*image.Paletted).Pix))
		}
		for y := range b.Dy() {
			for x := range b.Dx() {
				want := color.RGBAModel.Convert(f.Image.At(x+b.Min.X, y+b.Min.Y))
				if g := color.RGBAModel.Convert(got.Frames[i].Image.At(x, y)); g != want {
					t.Fatalf("frame %d (%d,%d) = %v, want %v", i, x, y, g, want)
				}
			}
		}
	}
	info, err := picsetgo.ExportFormatByExtension(".anim")
	if err != nil || info.Format != "anim" || !info.SupportsAnimation || !info.SupportsTransparency || info.SupportsPartialAlpha {
		t.Fatalf("registry info %+v, error %v", info, err)
	}
}

func TestExportANIMAll256ColorsAndMask(t *testing.T) {
	b := image.Rect(0, 0, 257, 2)
	// A small opening palette grows to all 256 colors on later frames.
	frames := []picsetgo.AnimationFrame{{Image: image.NewNRGBA(b)}}
	for i := range 3 {
		p := image.NewNRGBA(b)
		for x := range 256 {
			p.SetNRGBA(x, 0, color.NRGBA{R: uint8(x), A: 255})
		}
		p.SetNRGBA(256, i%2, color.NRGBA{A: 255})
		p.SetNRGBA(i, 0, color.NRGBA{R: 0xff, A: 255})
		p.SetNRGBA(0, 1, color.NRGBA{R: uint8(i), A: 255})
		frames = append(frames, picsetgo.AnimationFrame{Image: p})
	}
	src := &picsetgo.Image{Image: frames[0].Image, Frames: frames, Meta: map[string]any{
		"xAspect": 0, "yAspect": 255, "annotations": []string{"all frames"},
	}}
	data, err := picsetgo.EncodeBytes(src, "anim", nil)
	if err != nil {
		t.Fatal(err)
	}
	forms, err := animILBMForms(data)
	if err != nil {
		t.Fatal(err)
	}
	baseCMAP := exportChunks(t, forms[0])["CMAP"]
	for i := range forms {
		chunks := exportChunks(t, forms[i])
		if !bytes.Equal(chunks["BMHD"][14:16], []byte{0, 255}) {
			t.Errorf("frame %d bitmap header lost source aspect %v", i, chunks["BMHD"][14:16])
		}
		if _, present := chunks["ANNO"]; present != (i == 0) {
			t.Errorf("frame %d contains annotation: %v", i, present)
		}
		if !bytes.Equal(baseCMAP, chunks["CMAP"]) {
			t.Fatalf("frame %d reorders the same 256-color palette", i)
		}
		if got := chunks["ANHD"][0]; got != 0 {
			t.Fatalf("frame %d operation %d, want a masked ILBM keyframe", i, got)
		}
		if chunks["BMHD"][10] != 1 {
			t.Fatalf("frame %d full mask BODY requires ByteRun1", i)
		}
	}
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["planes"] != 8 || got.Meta["masking"] != 1 {
		t.Fatalf("metadata %v", got.Meta)
	}
	for i, f := range got.Frames {
		for y := range 2 {
			for x := range 257 {
				if got, want := color.RGBAModel.Convert(f.Image.At(x, y)), color.RGBAModel.Convert(frames[i].Image.At(x, y)); got != want {
					t.Fatalf("frame %d pixel (%d,%d) = %v, want %v", i, x, y, got, want)
				}
			}
		}
	}
}

func TestExportANIMValidationAndStill(t *testing.T) {
	base := image.NewRGBA(image.Rect(0, 0, 257, 1))
	many := image.NewRGBA(base.Bounds())
	for x := range 257 {
		many.SetRGBA(x, 0, color.RGBA{R: uint8(x), G: uint8(x >> 8), A: 255})
	}
	partial := image.NewRGBA(base.Bounds())
	partial.SetRGBA(7, 0, color.RGBA{A: 128})
	broken := &image.Paletted{Rect: base.Bounds(), Palette: color.Palette{color.Black}}
	var absent *image.RGBA
	for _, tc := range []struct {
		name  string
		frame image.Image
		delay int
	}{
		{"nil image", nil, 0}, {"typed nil image", absent, 0}, {"dimension mismatch", image.NewRGBA(image.Rect(0, 0, 2, 1)), 0},
		{"short paletted storage", broken, 0},
		{"partial alpha", partial, 0}, {"too many colors", many, 0}, {"negative time", base, -1}, {"oversized time", base, math.MaxInt},
	} {
		if tc.name == "oversized time" && uint64(math.MaxInt) < math.MaxUint32 {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			src := &picsetgo.Image{Image: base, Frames: []picsetgo.AnimationFrame{{Image: base}, {Image: tc.frame, Delay: tc.delay}}}
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, src, "anim", nil)
			var v *picsetgo.EncodeValidationError
			if !errors.As(err, &v) || dst.Len() != 0 {
				t.Fatalf("validation error=%v, bytes=%d", err, dst.Len())
			}
		})
	}
	img := &picsetgo.Image{Image: base, Frames: []picsetgo.AnimationFrame{{Image: partial}}}
	data, err := picsetgo.EncodeBytes(img, "anim", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationFirstFrame})
	if err != nil {
		t.Fatal(err)
	}
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil || len(got.Frames) != 1 || got.Frames[0].Delay != 10 {
		t.Fatalf("still frame: %v, %v", got, err)
	}
	if got.Meta["xAspect"] != 1 || got.Meta["yAspect"] != 1 {
		t.Fatalf("default pixel aspect = %v:%v", got.Meta["xAspect"], got.Meta["yAspect"])
	}
	img.Frames = nil
	if err := picsetgo.Encode(incompleteExportWriter{}, img, "anim", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
	if err := picsetgo.Encode(io.Discard, img, "anim", &picsetgo.EncodeOptions{FormatOptions: 123}); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatalf("options error: %v", err)
	}
}

func TestExportANIMRoundsElapsedTime(t *testing.T) {
	p := image.NewGray(image.Rect(0, 0, 1, 1))
	src := &picsetgo.Image{Image: p}
	for range 5 {
		src.Frames = append(src.Frames, picsetgo.AnimationFrame{Image: p, Delay: 2})
	}
	data, err := picsetgo.EncodeBytes(src, "anim", nil)
	if err != nil {
		t.Fatal(err)
	}
	forms, err := animILBMForms(data)
	if err != nil {
		t.Fatal(err)
	}
	var ticks uint32
	for i, form := range forms {
		h := exportChunks(t, form)["ANHD"]
		start, duration := binary.BigEndian.Uint32(h[10:]), binary.BigEndian.Uint32(h[14:])
		if start != ticks || duration < 1 {
			t.Fatalf("frame %d starts at %d for %d ticks", i, start, duration)
		}
		ticks += duration
	}
	if ticks != 6 {
		t.Fatalf("5 frames of 2 cs take %d ticks, want 6", ticks)
	}
}

func TestExportANIMReusesUnusedPaletteIndexForTransparency(t *testing.T) {
	palette := make(color.Palette, 256)
	for i := range palette {
		palette[i] = color.Gray{Y: uint8(i)}
	}
	palette[13] = color.Transparent
	p := image.NewPaletted(image.Rect(0, 0, 256, 1), palette)
	for i := range p.Pix {
		p.Pix[i] = uint8(i)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: p}, "anim", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta["masking"] != 2 {
		t.Fatalf("masking %v, want transparent index", got.Meta["masking"])
	}
	for x := range p.Pix {
		if g, w := color.RGBAModel.Convert(got.At(x, 0)), color.RGBAModel.Convert(p.At(x, 0)); g != w {
			t.Fatalf("pixel %d = %v, want %v", x, g, w)
		}
	}
}
