package ktx2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncodeRGBA8(t *testing.T) {
	parent := image.NewNRGBA(image.Rect(4, -6, 9, -1))
	img := parent.SubImage(image.Rect(5, -5, 7, -3)).(*image.NRGBA)
	img.SetNRGBA(5, -5, color.NRGBA{R: 123, G: 78, B: 9, A: 128})
	img.SetNRGBA(6, -5, color.NRGBA{R: 20, G: 30, B: 40})
	img.SetNRGBA(5, -4, color.NRGBA{R: 10, G: 60, B: 50, A: 255})
	img.SetNRGBA(6, -4, color.NRGBA{R: 255, G: 30, B: 140, A: 1})

	var buf bytes.Buffer
	if err := Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	got := buf.Bytes()
	if len(got) < 196 || string(got[:12]) != "\xabKTX 20\xbb\r\n\x1a\n" {
		t.Fatalf("invalid KTX2 identifier or file length %d", len(got))
	}
	u32, u64 := binary.LittleEndian.Uint32, binary.LittleEndian.Uint64
	header := []uint32{43, 1, 2, 2, 0, 0, 1, 1, 0}
	for i, want := range header {
		if field := u32(got[12+i*4:]); field != want {
			t.Errorf("header word %d = %d, want %d", i, field, want)
		}
	}
	if u64(got[64:]) != 0 || u64(got[72:]) != 0 {
		t.Fatal("unexpected supercompression global data")
	}

	dfdOffset, dfdLength := u32(got[48:]), u32(got[52:])
	if dfdOffset != 104 || dfdLength != 92 {
		t.Fatalf("DFD index = (%d, %d), want (104, 92)", dfdOffset, dfdLength)
	}
	dfd := got[dfdOffset : dfdOffset+dfdLength]
	words := []uint32{
		92, 0, 88<<16 | 2,
		1 | 1<<8 | 2<<16, 0, 4, 0,
		0 | 7<<16 | 0<<24, 0, 0, 255,
		8 | 7<<16 | 1<<24, 0, 0, 255,
		16 | 7<<16 | 2<<24, 0, 0, 255,
		24 | 7<<16 | 0x1f<<24, 0, 0, 255,
	}
	for i, want := range words {
		if word := u32(dfd[i*4:]); word != want {
			t.Errorf("DFD word %d = %#08x, want %#08x", i, word, want)
		}
	}

	kvdOffset, kvdLength := u32(got[56:]), u32(got[60:])
	if kvdOffset != 196 || kvdLength != 24 || len(got) < 220 {
		t.Fatalf("KVD index = (%d, %d), want (196, 24)", kvdOffset, kvdLength)
	}
	kvd := got[kvdOffset : kvdOffset+kvdLength]
	if u32(kvd) != 18 || string(kvd[4:]) != "KTXorientation\x00rd\x00\x00\x00" {
		t.Errorf("unexpected orientation metadata %q", kvd)
	}

	offset, length, uncompressed := u64(got[80:]), u64(got[88:]), u64(got[96:])
	if offset != 220 || length != 16 || uncompressed != length || len(got) != 236 {
		t.Fatalf("level index = (%d, %d, %d), file length = %d", offset, length, uncompressed, len(got))
	}
	want := []byte{123, 78, 9, 128, 20, 30, 40, 0, 10, 60, 50, 255, 255, 30, 140, 1}
	if pixels := got[offset:]; !bytes.Equal(pixels, want) {
		t.Errorf("pixel bytes = %v, want %v", pixels, want)
	}
}

func TestEncodeConvertsToStraightRGBA8(t *testing.T) {
	rgba := image.NewRGBA(image.Rect(-1, 2, 0, 3))
	rgba.SetRGBA(-1, 2, color.RGBA{R: 85, G: 17, A: 85})
	nrgba64 := image.NewNRGBA64(image.Rect(-1, 2, 0, 3))
	nrgba64.SetNRGBA64(-1, 2, color.NRGBA64{R: 0x9abc, G: 0x1234, B: 0x5678})
	for _, tc := range []struct {
		img  image.Image
		want []byte
	}{{rgba, []byte{255, 51, 0, 85}}, {nrgba64, []byte{0x9a, 0x12, 0x56, 0}}} {
		var buf bytes.Buffer
		if err := Encode(&buf, tc.img); err != nil {
			t.Fatal(err)
		}
		data := buf.Bytes()
		offset := binary.LittleEndian.Uint64(data[80:])
		if got := data[offset:]; !bytes.Equal(got, tc.want) {
			t.Errorf("%T pixel = %v, want %v", tc.img, got, tc.want)
		}
	}
}

func TestReencodeLinearUNORMAsSRGB(t *testing.T) {
	for _, tc := range []struct {
		name      string
		primaries byte
		transfer  byte
		swizzle   string
		want      []byte
	}{
		{"linear BT709", 1, 1, "rgba", []byte{188, 137, 99, 96}},
		{"linear BT709 with alpha swizzle", 1, 1, "agbr", []byte{165, 137, 99, 128}},
		{"unspecified primaries", 0, 1, "rgba", []byte{128, 64, 32, 96}},
		{"unspecified transfer", 1, 0, "rgba", []byte{128, 64, 32, 96}},
		{"sRGB transfer from descriptor", 1, 2, "rgba", []byte{128, 64, 32, 96}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels := bytes.Repeat([]byte{128, 64, 32, 96}, 2)
			input := ktxFixture(37, 2, 1, 4, 0, []string{"KTXswizzle\x00" + tc.swizzle}, [][]byte{pixels}, nil)
			dfd := binary.LittleEndian.Uint32(input[48:])
			input[dfd+13], input[dfd+14] = tc.primaries, tc.transfer
			img, err := DecodeMipLevel(bytes.NewReader(input), 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.Meta["sRGB"]; got != (tc.transfer == 2) {
				t.Errorf("sRGB metadata = %v", got)
			}
			output, err := picsetgo.EncodeBytes(img, "ktx2", &picsetgo.EncodeOptions{FormatOptions: &EncodeOptions{Mipmaps: 1}})
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 {
				offset := binary.LittleEndian.Uint64(output[80+i*24:])
				if got := output[offset : offset+4]; !bytes.Equal(got, tc.want) {
					t.Errorf("encoded level %d pixel = %v, want %v", i, got, tc.want)
				}
			}
			var single bytes.Buffer
			if err := Encode(&single, img); err != nil {
				t.Fatal(err)
			}
			offset := binary.LittleEndian.Uint64(single.Bytes()[80:])
			if got := single.Bytes()[offset : offset+4]; !bytes.Equal(got, tc.want) {
				t.Errorf("single-level export pixel = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEncodeMipLevels(t *testing.T) {
	img := image.NewNRGBA(image.Rect(3, 4, 8, 7))
	pixel := color.NRGBA{R: 237, G: 80, B: 2, A: 255}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.SetNRGBA(x, y, pixel)
		}
	}
	got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "ktx2",
		&picsetgo.EncodeOptions{FormatOptions: &EncodeOptions{Mipmaps: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 340 || binary.LittleEndian.Uint32(got[40:]) != 3 {
		t.Fatalf("expected a 340-byte KTX2 file with 3 levels, got %d bytes", len(got))
	}
	for i, level := range []struct {
		offset, length uint64
	}{{280, 60}, {272, 8}, {268, 4}} {
		index := got[80+i*24:]
		u64 := binary.LittleEndian.Uint64
		offset, length, uncompressed := u64(index), u64(index[8:]), u64(index[16:])
		if offset != level.offset || length != level.length || uncompressed != length {
			t.Errorf("level %d index = (%d, %d, %d), want (%d, %d, %d)", i, offset, length, uncompressed, level.offset, level.length, level.length)
			continue
		}
		want := bytes.Repeat([]byte{pixel.R, pixel.G, pixel.B, pixel.A}, int(length/4))
		if payload := got[offset : offset+length]; !bytes.Equal(payload, want) {
			t.Errorf("level %d pixels = %v, want %v", i, payload, want)
		}
	}
}

func TestEncodeMipFiltersSRGBInLinearLight(t *testing.T) {
	img := image.NewNRGBA(image.Rect(4, -1, 6, 1))
	for y := -1; y <= 0; y++ {
		img.SetNRGBA(4, y, color.NRGBA{A: 255})
		img.SetNRGBA(5, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	var buf bytes.Buffer
	err := (Encoder{}).Encode(&buf, &picsetgo.Image{Image: img}, &EncodeOptions{Mipmaps: 1})
	if err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	offset := binary.LittleEndian.Uint64(data[104:])
	if got, want := data[offset:offset+4], []byte{188, 188, 188, 255}; !bytes.Equal(got, want) {
		t.Errorf("mipmap pixel = %v, want %v", got, want)
	}
}

func TestEncodeMipFiltersWithAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	img.SetNRGBA(1, 0, color.NRGBA{B: 255})
	got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "ktx2",
		&picsetgo.EncodeOptions{FormatOptions: &EncodeOptions{Mipmaps: 1}})
	if err != nil {
		t.Fatal(err)
	}
	offset := binary.LittleEndian.Uint64(got[104:])
	if pixel, want := got[offset:offset+4], []byte{255, 0, 0, 64}; !bytes.Equal(pixel, want) {
		t.Errorf("mipmap pixel = %v, want %v", pixel, want)
	}
}

func TestEncodeOddMipAveragesWholeFootprint(t *testing.T) {
	// A 5×3 base covers 2.5×3 texels per output pixel. The center
	// column contributes half to each, and the outer rows count equally.
	img := image.NewNRGBA(image.Rect(-3, 4, 2, 7))
	for y := 4; y < 7; y++ {
		for x := -3; x < 2; x++ {
			img.SetNRGBA(x, y, color.NRGBA{A: 255})
		}
		img.SetNRGBA(-1, y, color.NRGBA{R: 255, A: 255})
	}
	img.SetNRGBA(-3, 4, color.NRGBA{G: 255})
	img.SetNRGBA(1, 6, color.NRGBA{B: 255, A: 255})
	out, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "ktx2", &picsetgo.EncodeOptions{FormatOptions: &EncodeOptions{Mipmaps: 1}})
	if err != nil {
		t.Fatal(err)
	}
	offset := binary.LittleEndian.Uint64(out[104:])
	// Left red is 1.5/6.5 after unpremultiplication, with 6.5/7.5 alpha.
	// Right red is 1.5/7.5 and blue is 1/7.5, with full alpha.
	if got, want := out[offset:offset+8], []byte{132, 0, 0, 221, 124, 0, 102, 255}; !bytes.Equal(got, want) {
		t.Fatalf("mip pixels = %v, want %v", got, want)
	}
}

func TestEncodeInvalidOptions(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 3, 2))}
	for _, option := range []any{EncodeOptions{}, &EncodeOptions{Mipmaps: -1}, &EncodeOptions{Mipmaps: 2}} {
		var buf bytes.Buffer
		if err := (Encoder{}).Encode(&buf, img, option); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || buf.Len() != 0 {
			t.Errorf("option %#v: expected ErrInvalidEncodeOptions and no output, got error %v and %d bytes", option, err, buf.Len())
		}
	}
}

func TestEncodeNilFormatOptionsUsesDefault(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	var typedNil *EncodeOptions
	var got, want bytes.Buffer
	enc := Encoder{}
	if err := enc.Encode(&got, img, typedNil); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode(&want, img, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Errorf("typed nil options produced different bytes from nil")
	}
}

func TestEncodeInvalidImage(t *testing.T) {
	for _, img := range []image.Image{
		nil,
		(*image.NRGBA)(nil),
		encoderBoundsImage{bounds: image.Rect(0, 0, 0, 3)},
		encoderBoundsImage{bounds: image.Rect(0, 0, 100_000, 100_000)},
		encoderBoundsImage{bounds: image.Rect(math.MinInt, 0, math.MaxInt, 1)},
		encoderBoundsImage{bounds: image.Rectangle{Min: image.Pt(math.MaxInt, 0), Max: image.Pt(math.MinInt, 1)}},
	} {
		var buf bytes.Buffer
		if err := Encode(&buf, img); err == nil || buf.Len() != 0 {
			t.Errorf("image %T: expected an error and no output, got error %v and %d bytes", img, err, buf.Len())
		}
	}
}

func TestEncodeRejectsOversizedMipChainBeforeWriting(t *testing.T) {
	img := &picsetgo.Image{Image: encoderBoundsImage{bounds: image.Rect(0, 0, 100_000_000, 1)}}
	var buf bytes.Buffer
	err := (Encoder{}).Encode(&buf, img, &EncodeOptions{Mipmaps: 1})
	if err == nil || buf.Len() != 0 {
		t.Errorf("expected an error and no output, got error %v and %d bytes", err, buf.Len())
	}
}

func TestEncodeWriterErrors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	if err := Encode((*bytes.Buffer)(nil), img); err == nil {
		t.Error("typed nil writer accepted")
	}
	for _, failCall := range []int{1, 2} {
		w := &encoderShortWriter{failCall: failCall}
		if err := Encode(w, img); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("short write on call %d returned %v", failCall, err)
		}
	}
}

type encoderBoundsImage struct {
	image.Image
	bounds image.Rectangle
}

func (i encoderBoundsImage) Bounds() image.Rectangle { return i.bounds }

type encoderShortWriter struct {
	call, failCall int
}

func (w *encoderShortWriter) Write(p []byte) (int, error) {
	w.call++
	if w.call == w.failCall {
		return len(p) - 1, nil
	}
	return len(p), nil
}

func TestEncodePVRTC2(t *testing.T) {
	for _, bpp := range []int{2, 4} {
		src := image.NewNRGBA(image.Rect(-3, 4, 12, 13))
		// Opaque grayscale levels use the two endpoints (2bpp) or all four
		// modulation values (4bpp). The bottom block row exercises alpha.
		grays := []uint8{0, 255}
		if bpp == 4 {
			grays = []uint8{0, 95, 159, 255}
		}
		for y := range 9 {
			for x := range 15 {
				v := grays[x%len(grays)]
				if x == 14 {
					v = 255
				}
				p := color.NRGBA{R: v, G: v, B: v, A: 255}
				if y == 8 {
					p = color.NRGBA{255, 255, 255, 255}
					if x%2 == 0 {
						p = color.NRGBA{}
					}
				}
				src.SetNRGBA(x-3, y+4, p)
			}
		}
		var encoded bytes.Buffer
		err := (Encoder{}).Encode(&encoded, &picsetgo.Image{Image: src}, &EncodeOptions{Mipmaps: 3, PVRTC2BPP: bpp})
		if err != nil {
			t.Fatal(err)
		}
		data := encoded.Bytes()
		d := binary.LittleEndian.Uint32(data[48:])
		if data[d+12] != 165 || data[d+16] != byte(16/bpp-1) || data[d+17] != 3 || data[d+20] != 8 || data[d+30] != 63 {
			t.Fatalf("invalid PVRTC2 descriptor for %d bpp", bpp)
		}
		for level := range 4 {
			w, h := max(1, 15>>level), max(1, 9>>level)
			index := data[80+level*24:]
			width := 16 / bpp
			n := 8 * ((w + width - 1) / width) * ((h + 3) / 4)
			if binary.LittleEndian.Uint64(index)%8 != 0 || binary.LittleEndian.Uint64(index[8:]) != uint64(n) {
				t.Fatalf("invalid level %d index", level)
			}
			got, err := DecodeMipLevel(bytes.NewReader(data), level)
			if err != nil || got.Bounds() != image.Rect(0, 0, w, h) {
				t.Fatalf("level %d: %v", level, err)
			}
			if level != 0 {
				continue
			}
			for y := range h {
				for x := range w {
					// Compare straight RGBA, including fully transparent texels.
					p := got.Image.(*image.NRGBA).NRGBAAt(x, y)
					want := src.NRGBAAt(x-3, y+4)
					if p != want {
						t.Fatalf("%d bpp (%d,%d) = %v, want %v", bpp, x, y, p, want)
					}
				}
			}
		}
	}
	var out bytes.Buffer
	err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}, &EncodeOptions{PVRTC2BPP: 3})
	if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
		t.Fatal("invalid bitrate", err, out.Len())
	}
}
