package picsetgo

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"reflect"
	"testing"
)

func exportImage() *Image {
	img := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	img.SetNRGBA64(0, 0, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xdef0})
	return &Image{Image: img}
}

func TestSharedExportsAndLegacyHelpers(t *testing.T) {
	img := exportImage()
	for _, tc := range []struct {
		format string
		legacy func(*Image) ([]byte, error)
		url    func(*Image) (string, error)
	}{
		{"png", EncodePNG, EncodeDataURL}, {"gif", EncodeGIF, EncodeGIFDataURL},
	} {
		t.Run(tc.format, func(t *testing.T) {
			var out bytes.Buffer
			if err := Encode(&out, img, tc.format, nil); err != nil {
				t.Fatal(err)
			}
			want, err := tc.legacy(img)
			if err != nil || !bytes.Equal(out.Bytes(), want) {
				t.Fatalf("legacy differs: %v", err)
			}
			data, err := EncodeBytes(img, tc.format, nil)
			if err != nil || !bytes.Equal(data, want) {
				t.Fatalf("bytes differ: %v", err)
			}
			url, err := EncodeDataURLAs(img, tc.format, nil)
			if err != nil || url != "data:image/"+tc.format+";base64,"+base64.StdEncoding.EncodeToString(want) {
				t.Fatalf("url=%q,%v", url, err)
			}
			oldURL, err := tc.url(img)
			if err != nil || oldURL != url {
				t.Fatalf("legacy url differs: %v", err)
			}
		})
	}
	pngInfo, err := ExportFormat("PNG")
	if err != nil || !pngInfo.SupportsTransparency || !pngInfo.SupportsPartialAlpha || pngInfo.SupportsAnimation || pngInfo.MaxBitDepth != 16 {
		t.Fatalf("PNG capabilities: %+v %v", pngInfo, err)
	}
	gifInfo, err := ExportFormat("gif")
	if err != nil || !gifInfo.SupportsTransparency || gifInfo.SupportsPartialAlpha || !gifInfo.SupportsAnimation || gifInfo.MaxBitDepth != 8 {
		t.Fatalf("GIF capabilities: %+v %v", gifInfo, err)
	}
}

func TestPNGOptionsPreservePixelsAndRejectInvalidOptions(t *testing.T) {
	img := exportImage()
	for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression} {
		data, err := EncodeBytes(img, "png", &EncodeOptions{FormatOptions: &PNGOptions{CompressionLevel: level}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for x := 0; x < 2; x++ {
			if got.At(x, 0) != img.Image.At(x, 0) {
				t.Fatalf("pixel %d: %v want %v", x, got.At(x, 0), img.Image.At(x, 0))
			}
		}
	}
	var nilOptions *PNGOptions
	if _, err := EncodeBytes(img, "png", &EncodeOptions{FormatOptions: nilOptions}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format  string
		options any
	}{
		{"png", &PNGOptions{CompressionLevel: 99}}, {"png", "wrong type"}, {"gif", &PNGOptions{}},
	} {
		var out bytes.Buffer
		err := Encode(&out, img, tc.format, &EncodeOptions{FormatOptions: tc.options})
		if !errors.Is(err, ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("invalid options wrote output: %v %x", err, out.Bytes())
		}
	}
}

func TestExportAnimationPolicy(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	second := image.NewPaletted(first.Bounds(), pal)
	second.SetColorIndex(0, 0, 1)
	img := &Image{Image: first, Frames: []AnimationFrame{{first, 3}, {second, 7}}, Meta: map[string]any{"width": 1, "height": 1}}
	originalFrames := append([]AnimationFrame(nil), img.Frames...)
	for _, tc := range []struct {
		mode   AnimationMode
		frames int
	}{
		{AnimationAuto, 2}, {AnimationFirstFrame, 1}, {AnimationAllFrames, 2},
	} {
		data, err := EncodeBytes(img, "gif", &EncodeOptions{Animation: tc.mode})
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil || len(decoded.Image) != tc.frames {
			t.Fatalf("mode=%v got=%v err=%v", tc.mode, decoded, err)
		}
		if tc.frames == 2 && (!reflect.DeepEqual(decoded.Delay, []int{3, 7}) || decoded.Image[1].ColorIndexAt(0, 0) != 1) {
			t.Fatal("animation changed")
		}
	}
	for _, mode := range []AnimationMode{AnimationAuto, AnimationFirstFrame} {
		if _, err := EncodeBytes(img, "png", &EncodeOptions{Animation: mode}); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := Encode(&out, img, "png", &EncodeOptions{Animation: AnimationAllFrames}); !errors.Is(err, ErrAnimationNotSupported) || out.Len() != 0 {
		t.Fatalf("animation silently discarded: %v", err)
	}
	if _, err := EncodeBytes(exportImage(), "png", &EncodeOptions{Animation: AnimationAllFrames}); err != nil {
		t.Fatalf("still input rejected: %v", err)
	}
	if !reflect.DeepEqual(img.Frames, originalFrames) || img.Image != first || len(img.Meta) != 2 {
		t.Fatal("source changed")
	}
}

type exportFailWriter struct{ err error }

func (w exportFailWriter) Write([]byte) (int, error) { return 0, w.err }

func TestExportErrorsAndWriterOwnership(t *testing.T) {
	cause := errors.New("writer failed")
	for _, format := range []string{"png", "gif"} {
		err := Encode(exportFailWriter{cause}, exportImage(), format, nil)
		var typed *EncodeError
		if !errors.Is(err, cause) || !errors.As(err, &typed) || typed.Format != format {
			t.Fatalf("writer error=%v", err)
		}
	}
	for _, img := range []*Image{nil, {}} {
		if err := Encode(io.Discard, img, "png", nil); err == nil {
			t.Fatal("nil image accepted")
		}
	}
	if err := Encode(nil, exportImage(), "png", nil); err == nil {
		t.Fatal("nil writer accepted")
	}
	if err := Encode(io.Discard, exportImage(), "missing", nil); !errors.Is(err, ErrUnsupportedExportFormat) {
		t.Fatalf("unknown format: %v", err)
	}
	if _, err := ExportFormatByExtension("missing"); !errors.Is(err, ErrUnsupportedExportFormat) {
		t.Fatalf("unknown extension: %v", err)
	}
	if _, err := EncodeBytes(exportImage(), "png", &EncodeOptions{Animation: AnimationMode(99)}); !errors.Is(err, ErrInvalidEncodeOptions) {
		t.Fatalf("unknown animation mode: %v", err)
	}
}

func TestCustomEncoderOptionsAndPartialFailure(t *testing.T) {
	isolatedEncoders(t)
	type options struct{ value string }
	opts := &options{"requested"}
	cause := errors.New("encoder failed after writing")
	fail := false
	if err := RegisterEncoder(&testEncoder{info: encoderInfo("custom"), encode: func(w io.Writer, img *Image, got any) error {
		if got != opts {
			t.Fatalf("options lost: %v", got)
		}
		if len(img.Frames) != 0 {
			t.Fatal("still encoder received animation frames")
		}
		// Registration in a callback proves no registry lock is held.
		_ = RegisterEncoder(&testEncoder{info: encoderInfo("during-export")})
		if _, err := io.WriteString(w, opts.value); err != nil {
			return err
		}
		if fail {
			return cause
		}
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	img := exportImage()
	img.Frames = []AnimationFrame{{Image: img.Image, Delay: 3}}
	encodeOpts := &EncodeOptions{FormatOptions: opts}
	url, err := EncodeDataURLAs(img, "CUSTOM", encodeOpts)
	if err != nil || url != "data:image/x-custom;base64,"+base64.StdEncoding.EncodeToString([]byte("requested")) {
		t.Fatalf("url=%q,%v", url, err)
	}
	if len(img.Frames) != 1 {
		t.Fatal("source frames changed")
	}
	fail = true
	if b, err := EncodeBytes(img, "custom", encodeOpts); b != nil || !errors.Is(err, cause) {
		t.Fatalf("partial bytes returned: %q %v", b, err)
	}
	if s, err := EncodeDataURLAs(img, "custom", encodeOpts); s != "" || !errors.Is(err, cause) {
		t.Fatalf("partial URL returned: %q %v", s, err)
	}
}
