package jpegxr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func TestBitReader(t *testing.T) {
	r := bitReader{data: []byte{0xad, 0x73, 0x00}}
	if a, b, c := r.read(3), r.read(8), r.read(5); a != 5 || b != 107 || c != 19 {
		t.Fatalf("cross-byte reads = %d, %d, %d", a, b, c)
	}
	if r.signed(4) != 0 || r.read(4) != 0 || r.err != nil {
		t.Fatal("zero magnitude incorrectly consumed a sign")
	}
	if r.read(1) != 0 || !errors.Is(r.err, io.ErrUnexpectedEOF) {
		t.Fatalf("read past end: %v", r.err)
	}
	r = bitReader{data: []byte{0xb0}}
	if v := r.signed(3); v != -5 {
		t.Fatalf("signed magnitude = %d, want -5", v)
	}
}

func TestCodestreamHeader(t *testing.T) {
	data := fixtureBytes(t, "rgb-tiled-frequency.jxr")
	offset := bytes.Index(data, []byte("WMPHOTO\x00"))
	h, err := readCodestream(bytes.NewReader(data[offset:]))
	if err != nil {
		t.Fatal(err)
	}
	if h.width != 51 || h.height != 41 || !h.frequency || h.overlap != 1 || h.colorFormat != 3 ||
		len(h.tileX) != 3 || len(h.tileY) != 3 {
		t.Fatalf("unexpected codestream header %+v", h)
	}
	for i := 0; i < h.headerBytes; i++ {
		if _, err := readCodestream(bytes.NewReader(data[offset : offset+i])); err == nil {
			t.Fatalf("accepted truncated codestream header (%d bytes)", i)
		}
	}
}

func TestReferencePixels(t *testing.T) {
	for _, name := range []string{
		"gray-spatial.wdp", "rgb-spatial.hdp", "gray-lossy.jxr", "rgb-tiled-frequency.jxr",
		"rgb420.jxr", "rgb422.jxr", "rgb-dc.jxr", "rgb-lp.jxr", "rgb-no-flex.jxr", "rgb-trim.jxr",
		"rgba-planar.jxr", "rgba-interleaved.jxr", "rgba-lossy420.jxr", "gray16.jxr", "rgb16.jxr",
		"rgb-hard444-2.jxr", "rgb-hard420-2.jxr", "rgb-hard422-2.jxr", "gray-lossy-legacy.jxr", "rgb420-legacy.jxr",
		"t835-rgba-planar.jxr", "t835-quant-spatial.jxr", "t835-quant-frequency.jxr",
	} {
		t.Run(name, func(t *testing.T) {
			data := fixtureBytes(t, name)
			got, err := Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			config, err := DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if config.Width != got.Bounds().Dx() || config.Height != got.Bounds().Dy() ||
				config.ColorModel != got.ColorModel() {
				t.Fatalf("config %v, decoded %v (%T)", config, got.Bounds(), got)
			}
			base := name[:len(name)-len(filepath.Ext(name))]
			if base == "t835-rgba-planar" {
				base = "rgba-planar"
			}
			if base == "rgb16" {
				checkRGB16(t, got)
				return
			}
			want, err := png.Decode(bytes.NewReader(fixtureBytes(t, base+".png")))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != want.Bounds() {
				t.Fatalf("bounds %v, want %v", got.Bounds(), want.Bounds())
			}
			for y := range got.Bounds().Dy() {
				for x := range got.Bounds().Dx() {
					g := straight64(got.At(x, y))
					w := straight64(want.At(x, y))
					if g != w {
						t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, g, w)
					}
				}
			}
		})
	}
}

func straight64(c color.Color) color.Color {
	if p, ok := c.(color.NRGBA); ok {
		return color.NRGBA64{R: uint16(p.R) * 257, G: uint16(p.G) * 257, B: uint16(p.B) * 257, A: uint16(p.A) * 257}
	}
	return color.NRGBA64Model.Convert(c)
}

func checkRGB16(t *testing.T, got image.Image) {
	t.Helper()
	want := fixtureBytes(t, "rgb16.rgb16")
	if got.Bounds() != image.Rect(0, 0, 51, 41) || len(want) != 51*41*6 {
		t.Fatal("unexpected raster size")
	}
	for y := range 41 {
		for x := range 51 {
			i := (y*51 + x) * 6
			w := color.NRGBA64{R: binary.BigEndian.Uint16(want[i:]), G: binary.BigEndian.Uint16(want[i+2:]), B: binary.BigEndian.Uint16(want[i+4:]), A: 65535}
			if g := got.At(x, y); g != w {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, g, w)
			}
		}
	}
}

func fixtureBytes(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func FuzzCodestream(f *testing.F) {
	for _, name := range []string{"rgb-spatial.hdp", "rgb-tiled-frequency.jxr", "rgba-interleaved.jxr"} {
		data := fixtureBytes(f, name)
		offset := bytes.Index(data, []byte("WMPHOTO\x00"))
		f.Add(data[offset:])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		h, err := readCodestream(bytes.NewReader(data))
		if err == nil {
			_, _ = readTilePackets(data, h)
		}
	})
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"gray-spatial.wdp", "rgb-tiled-frequency.jxr", "rgba-planar.jxr", "rgba-interleaved.jxr",
		"rgbafloat-interleaved.jxr", "cmyk-spatial.jxr", "bilevel-white0.jxr", "rgb-dc.jxr",
	} {
		f.Add(fixtureBytes(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Decode(bytes.NewReader(data))
	})
}

func BenchmarkDecode(b *testing.B) {
	for _, name := range []string{"gray-spatial.wdp", "rgba-interleaved.jxr", "bench-640x480.jxr", "bench-1920x1080.jxr"} {
		b.Run(name, func(b *testing.B) {
			input := fixtureBytes(b, name)
			b.SetBytes(int64(len(input)))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := (Decoder{}).Decode(input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestSpecialPixelFormats(t *testing.T) {
	t.Run("CMYK", func(t *testing.T) {
		input := fixtureBytes(t, "cmyk-spatial.jxr")
		img, err := (Decoder{}).Decode(input)
		if err != nil {
			t.Fatal(err)
		}
		raster, ok := img.Image.(*image.CMYK)
		if !ok {
			t.Fatalf("got %T, want CMYK", img.Image)
		}
		config, err := DecodeConfig(bytes.NewReader(input))
		if err != nil || config.ColorModel != color.CMYKModel {
			t.Fatalf("CMYK config %v, error %v", config, err)
		}
		want := fixtureBytes(t, "cmyk-spatial.cmyk")
		if !bytes.Equal(raster.Pix, want) {
			t.Fatal("native CMYK samples differ from the reference")
		}
	})
	for _, name := range []string{"bilevel-black0", "bilevel-white0"} {
		t.Run(name, func(t *testing.T) {
			input := fixtureBytes(t, name+".jxr")
			img, err := (Decoder{}).Decode(input)
			if err != nil {
				t.Fatal(err)
			}
			raster, ok := img.Image.(*image.Gray)
			if !ok {
				t.Fatalf("got %T, want Gray", img.Image)
			}
			want := fixtureBytes(t, name+".gray")
			if !bytes.Equal(raster.Pix, want) {
				t.Fatal("bilevel samples differ from the reference")
			}
		})
	}
}

func TestMalformedTilePackets(t *testing.T) {
	for _, name := range []string{"rgb-spatial.hdp", "rgb-tiled-frequency.jxr"} {
		t.Run(name, func(t *testing.T) {
			file := fixtureBytes(t, name)
			c, err := readContainer(bytes.NewReader(file), int64(len(file)))
			if err != nil {
				t.Fatal(err)
			}
			stream := file[c.primary.start:c.primary.end]
			h, err := readCodestream(bytes.NewReader(stream))
			if err != nil {
				t.Fatal(err)
			}
			packets, err := readTilePackets(stream, h)
			if err != nil {
				t.Fatal(err)
			}
			firstPacket := bytes.Index(stream[h.headerBytes:], packets[0]) + h.headerBytes
			corrupt := bytes.Clone(stream)
			corrupt[firstPacket] = 0xff
			if _, err := decodeCodestream(corrupt, h, c.format, len(file)); err == nil {
				t.Fatal("accepted an invalid tile start code")
			}
			if _, err := decodeCodestream(stream[:len(stream)-20], h, c.format, len(file)); err == nil {
				t.Fatal("accepted truncated entropy data")
			}
			if h.indexed {
				corrupt = bytes.Clone(stream)
				corrupt[h.headerBytes+2] = 0xfa
				if _, err := decodeCodestream(corrupt, h, c.format, len(file)); err == nil {
					t.Fatal("accepted tile index pointing outside the stream")
				}
			}
		})
	}
}

func TestPremultipliedReferencePixels(t *testing.T) {
	input := fixtureBytes(t, "t835-premultiplied.jxr")
	got, err := (Decoder{}).Decode(input)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := DecodeConfig(bytes.NewReader(input))
	if err != nil || cfg.ColorModel != color.RGBAModel {
		t.Fatalf("DecodeConfig: %v, %v", cfg, err)
	}
	native, ok := got.Image.(*image.RGBA)
	if !ok {
		t.Fatalf("expected premultiplied RGBA, got %T", got.Image)
	}
	if want := fixtureBytes(t, "t835-premultiplied.rgba"); !bytes.Equal(native.Pix, want) {
		t.Fatal("premultiplied RGBA samples differ from the T.835 reference")
	}
}

func TestDecodeHonorsRetainedMemory(t *testing.T) {
	file := fixtureBytes(t, "gray-spatial.wdp")
	c, err := readContainer(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	stream := file[c.primary.start:c.primary.end]
	h, err := readCodestream(bytes.NewReader(stream))
	if err != nil {
		t.Fatal(err)
	}
	// This represents a large metadata region or an already decoded
	// primary raster retained while decoding a separate alpha stream.
	_, err = decodeCodestream(stream, h, c.format, imagelimit.MaxBytes)
	if err == nil {
		t.Fatal("codestream decoder ignored retained buffers")
	}
}
