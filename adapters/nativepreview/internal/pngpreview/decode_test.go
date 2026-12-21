//go:build cgo

package pngpreview

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func encodedPNG(t *testing.T, source image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, source); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestDecodePreservesPNGColorFormats(t *testing.T) {
	for _, source := range []image.Image{
		image.NewGray(image.Rect(0, 0, 5, 3)), image.NewGray16(image.Rect(0, 0, 5, 3)),
		image.NewNRGBA(image.Rect(0, 0, 5, 3)), image.NewNRGBA64(image.Rect(0, 0, 5, 3)),
		image.NewPaletted(image.Rect(0, 0, 5, 3), color.Palette{color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 128}}),
	} {
		// Populate nonuniform pixels, including transparency, then independently
		// compare the lossless native conversion against Go's standard decoder.
		for y := 0; y < 3; y++ {
			for x := 0; x < 5; x++ {
				c := color.NRGBA{R: uint8(x * 40), G: uint8(y * 70), B: 90, A: uint8(80 + x*20)}
				switch im := source.(type) {
				case *image.Gray:
					im.Set(x, y, c)
				case *image.Gray16:
					im.Set(x, y, c)
				case *image.NRGBA:
					im.Set(x, y, c)
				case *image.NRGBA64:
					im.Set(x, y, c)
				case *image.Paletted:
					im.SetColorIndex(x, y, uint8((x+y)%2))
				}
			}
		}
		data := encodedPNG(t, source)
		want, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(t.Context(), data, 10)
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds() != want.Bounds() {
			t.Fatalf("bounds %v want %v", got.Bounds(), want.Bounds())
		}
		for y := 0; y < 3; y++ {
			for x := 0; x < 5; x++ {
				w := color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
				g := got.NRGBAAt(x, y)
				// 16-bit samples are stripped to their high byte; Go's model rounds.
				for i, pair := range [][2]uint8{{g.R, w.R}, {g.G, w.G}, {g.B, w.B}, {g.A, w.A}} {
					if int(pair[0])-int(pair[1]) < -1 || int(pair[0])-int(pair[1]) > 1 {
						t.Fatalf("%T pixel %d,%d channel%d got%v want%v", source, x, y, i, g, w)
					}
				}
			}
		}
	}
}

func TestDecodeAreaAveragePreservesAlpha(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		source.SetNRGBA(0, y, color.NRGBA{R: 255, A: 255})
		source.SetNRGBA(1, y, color.NRGBA{B: 255, A: 0})
		source.SetNRGBA(2, y, color.NRGBA{G: 80, B: 160, A: 128})
		source.SetNRGBA(3, y, color.NRGBA{G: 80, B: 160, A: 128})
	}
	got, err := Decode(t.Context(), encodedPNG(t, source), 2)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{{R: 255, A: 128}, {G: 80, B: 160, A: 128}} {
		if c := got.NRGBAAt(x, 0); c != want {
			t.Fatalf("area pixel%d=%v want%v", x, c, want)
		}
	}
}

func appendChunk(b *bytes.Buffer, kind string, data []byte) {
	_ = binary.Write(b, binary.BigEndian, uint32(len(data)))
	b.WriteString(kind)
	b.Write(data)
	_ = binary.Write(b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
}

// Encode the seven raw Adam7 passes independently of libpng. This also covers
// small images with empty passes, rather than just one uniform test image.
func adam7PNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var out, compressed bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	var header [13]byte
	binary.BigEndian.PutUint32(header[:4], uint32(width))
	binary.BigEndian.PutUint32(header[4:8], uint32(height))
	header[8], header[9], header[12] = 8, 6, 1
	appendChunk(&out, "IHDR", header[:])
	z := zlib.NewWriter(&compressed)
	for _, p := range [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}} {
		if p[0] >= width {
			continue
		}
		for y := p[1]; y < height; y += p[3] {
			_, _ = z.Write([]byte{0})
			for x := p[0]; x < width; x += p[2] {
				_, _ = z.Write([]byte{uint8(x * 20), uint8(y * 20), 90, 255})
			}
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	appendChunk(&out, "IDAT", compressed.Bytes())
	appendChunk(&out, "IEND", nil)
	return out.Bytes()
}

func TestDecodeAdam7AndUnevenAreaBuckets(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {2, 3}, {9, 9}, {5, 3}} {
		data := adam7PNG(t, size[0], size[1])
		full, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(t.Context(), data, 16)
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; x++ {
				if g, w := got.NRGBAAt(x, y), color.NRGBAModel.Convert(full.At(x, y)); g != w {
					t.Fatalf("Adam7 %v pixel%d,%d=%v want%v", size, x, y, g, w)
				}
			}
		}
	}
	got, err := Decode(t.Context(), adam7PNG(t, 5, 3), 2)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{{R: 20, G: 20, B: 90, A: 255}, {R: 70, G: 20, B: 90, A: 255}} {
		if g := got.NRGBAAt(x, 0); g != want {
			t.Fatalf("uneven area pixel%d=%v want%v", x, g, want)
		}
	}
}

type cancelOnPoll struct {
	context.Context
	cancel context.CancelFunc
	polls  int
}

func (c *cancelOnPoll) Err() error {
	c.polls++
	if c.polls == 3 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestDecodeCancellationBetweenRowBatches(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	polled := &cancelOnPoll{Context: ctx, cancel: cancel}
	got, err := Decode(polled, encodedPNG(t, image.NewNRGBA(image.Rect(0, 0, 100, 300))), 32)
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("cancelled decode=%v err=%v", got, err)
	}
}

func TestDecodeRejectsMalformedAndExcessiveInputs(t *testing.T) {
	data := adam7PNG(t, 9, 9)
	badCRC := append([]byte(nil), data...)
	badCRC[len(badCRC)-1] ^= 1
	var huge bytes.Buffer
	huge.WriteString("\x89PNG\r\n\x1a\n")
	var header [13]byte
	binary.BigEndian.PutUint32(header[:4], 1000000)
	binary.BigEndian.PutUint32(header[4:8], 1000000)
	header[8], header[9] = 8, 6
	appendChunk(&huge, "IHDR", header[:])
	appendChunk(&huge, "IDAT", nil)
	appendChunk(&huge, "IEND", nil)
	for _, input := range [][]byte{nil, []byte("not png"), data[:len(data)/2], badCRC, huge.Bytes()} {
		if got, err := Decode(t.Context(), input, 16); err == nil || got != nil {
			t.Fatalf("accepted invalid PNG (%d bytes): %v", len(input), err)
		}
	}
}
