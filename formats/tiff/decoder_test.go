package tiff

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	native "github.com/rabenauge/picsetgo/metadata/tiff"
	stdtiff "golang.org/x/image/tiff"
)

// A hand-built, single-strip Gray8 TIFF with its IFD before two sample bytes.
// Keeping dimensions independent of raster length permits allocation-limit tests.
func grayTIFF(order binary.ByteOrder, width, height uint32) []byte {
	data := make([]byte, 124)
	if order == binary.LittleEndian {
		copy(data, "II\x2a\x00")
	} else {
		copy(data, "MM\x00\x2a")
	}
	order.PutUint32(data[4:8], 8)
	order.PutUint16(data[8:10], 9)
	for i, entry := range []struct {
		tag, kind uint16
		value     uint32
	}{
		{256, 4, width}, {257, 4, height}, {258, 3, 8}, {259, 3, 1},
		{262, 3, 1}, {273, 4, 122}, {277, 3, 1}, {278, 4, height}, {279, 4, 2},
	} {
		off := 10 + i*12
		order.PutUint16(data[off:off+2], entry.tag)
		order.PutUint16(data[off+2:off+4], entry.kind)
		order.PutUint32(data[off+4:off+8], 1)
		if entry.kind == 3 {
			order.PutUint16(data[off+8:off+10], uint16(entry.value))
		} else {
			order.PutUint32(data[off+8:off+12], entry.value)
		}
	}
	data[122], data[123] = 0x12, 0xe4
	return data
}

func checkTIFFAndPNG(t *testing.T, data []byte, want []color.Color) {
	t.Helper()
	original := bytes.Clone(data)
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "tiff" || decoded.Meta["width"] != 2 || decoded.Meta["height"] != 1 {
		t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
	}
	seekable, err := picsetgo.DecodeReader(bytes.NewReader(data))
	if err != nil || !reflect.DeepEqual(seekable, decoded) {
		t.Fatalf("seekable decode differs from byte decode, error %v", err)
	}
	forward, err := Decode(struct{ io.Reader }{bytes.NewReader(data)})
	if err != nil || !reflect.DeepEqual(forward, decoded) {
		t.Fatalf("forward-only decode differs from byte decode, error %v", err)
	}
	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range []image.Image{decoded.Image, exported} {
		if img.Bounds() != image.Rect(0, 0, 2, 1) {
			t.Fatalf("bounds=%v", img.Bounds())
		}
		for x, expected := range want {
			var model color.Model = color.NRGBA64Model
			if _, eightBit := expected.(color.NRGBA); eightBit {
				model = color.NRGBAModel
			}
			if got := model.Convert(img.At(x, 0)); got != expected {
				t.Fatalf("pixel(%d,0)=%v, want %v", x, got, expected)
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("input changed")
	}
}

func TestTIFFByteOrders(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			checkTIFFAndPNG(t, grayTIFF(order, 2, 1), []color.Color{
				color.NRGBA64{0x1212, 0x1212, 0x1212, 0xffff}, color.NRGBA64{0xe4e4, 0xe4e4, 0xe4e4, 0xffff},
			})
		})
	}
}

func TestTIFFIndependentBigEndianRGB16Fixture(t *testing.T) {
	// Encoded from a two-pixel 16-bit PPM with ImageMagick/libtiff, rather
	// than the Go TIFF encoder used by the other color tests.
	const fixture = "TU0AKgAAABQSNFZ4mryrzUMhI0UADwEAAAMAAAABAAIAAAEBAAMAAAABAAEAAAECAAMAAAADAAAAzgEDAAMAAAABAAEAAAEGAAMAAAABAAIAAAEKAAMAAAABAAEAAAERAAQAAAABAAAACAESAAMAAAABAAEAAAEVAAMAAAABAAMAAAEWAAMAAAABAAEAAAEXAAQAAAABAAAADAEcAAMAAAABAAEAAAEpAAMAAAACAAAAAQE+AAUAAAACAAABBAE/AAUAAAAGAAAA1AAAAAAAEAAQABAAUeuFAIAAAACo9cMCAAAAAEzMzQEAAAAATMzNAIAAAABMzM0CAAAAAPXCjxAAAAAAoBo3AgAAAAAKhysAIAAA"
	data, err := base64.StdEncoding.DecodeString(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("MM\x00\x2a")) {
		t.Fatalf("fixture is not big-endian TIFF: %x", data[:4])
	}
	checkTIFFAndPNG(t, data, []color.Color{
		color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xffff},
		color.NRGBA64{R: 0xabcd, G: 0x4321, B: 0x2345, A: 0xffff},
	})
}

func TestTIFFColorPrecisionAndAlpha(t *testing.T) {
	rgba := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	rgba.SetNRGBA(0, 0, color.NRGBA{255, 25, 80, 128})
	rgba.SetNRGBA(1, 0, color.NRGBA{12, 34, 56, 0})
	deep := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	deep.SetNRGBA64(0, 0, color.NRGBA64{0x1234, 0x5678, 0x9abc, 1})
	deep.SetNRGBA64(1, 0, color.NRGBA64{0xabcd, 0x4321, 0x2345, 0})
	gray := image.NewGray16(image.Rect(0, 0, 2, 1))
	gray.SetGray16(0, 0, color.Gray16{Y: 0x1234})
	gray.SetGray16(1, 0, color.Gray16{Y: 0xabcd})
	for _, tc := range []struct {
		name   string
		source image.Image
		want   []color.Color
	}{
		{"RGBA8", rgba, []color.Color{color.NRGBA{255, 25, 80, 128}, color.NRGBA{12, 34, 56, 0}}},
		{"RGBA16", deep, []color.Color{color.NRGBA64{0x1234, 0x5678, 0x9abc, 1}, color.NRGBA64{0xabcd, 0x4321, 0x2345, 0}}},
		{"gray16", gray, []color.Color{color.NRGBA64{0x1234, 0x1234, 0x1234, 0xffff}, color.NRGBA64{0xabcd, 0xabcd, 0xabcd, 0xffff}}},
	} {
		for _, compression := range []stdtiff.CompressionType{stdtiff.Uncompressed, stdtiff.Deflate} {
			t.Run(fmt.Sprintf("%s/compression=%d", tc.name, compression), func(t *testing.T) {
				var data bytes.Buffer
				if err := stdtiff.Encode(&data, tc.source, &stdtiff.Options{Compression: compression}); err != nil {
					t.Fatal(err)
				}
				checkTIFFAndPNG(t, data.Bytes(), tc.want)
			})
		}
	}
}

func TestTIFFUnsortedDirectoryEntries(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			data := grayTIFF(order, 2, 1)
			// Exchange StripOffsets (273) and SamplesPerPixel (277).
			first, second := 10+5*12, 10+6*12
			entry := bytes.Clone(data[first : first+12])
			copy(data[first:first+12], data[second:second+12])
			copy(data[second:second+12], entry)
			checkTIFFAndPNG(t, data, []color.Color{
				color.NRGBA64{0x1212, 0x1212, 0x1212, 0xffff},
				color.NRGBA64{0xe4e4, 0xe4e4, 0xe4e4, 0xffff},
			})
		})
	}
}

func TestTIFFUncompressedSingleStripWithoutByteCounts(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			data := grayTIFF(order, 2, 1)
			// Remove StripByteCounts (279), leaving the raster and its offset intact.
			order.PutUint16(data[8:10], 8)
			clear(data[106:122])
			checkTIFFAndPNG(t, data, []color.Color{
				color.NRGBA64{0x1212, 0x1212, 0x1212, 0xffff},
				color.NRGBA64{0xe4e4, 0xe4e4, 0xe4e4, 0xffff},
			})
		})
	}
}

func TestTIFFOneBitScannerStripWithoutByteCounts(t *testing.T) {
	data := grayTIFF(binary.LittleEndian, 8, 1)
	binary.LittleEndian.PutUint16(data[42:44], 1) // BitsPerSample
	binary.LittleEndian.PutUint16(data[8:10], 8)  // omit StripByteCounts
	clear(data[106:122])
	data[122] = 0x80 // white then black in min-is-black photometric mode
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 8, 1) {
		t.Fatalf("bounds=%v", decoded.Bounds())
	}
	if got := color.GrayModel.Convert(decoded.At(0, 0)); got != (color.Gray{Y: 255}) {
		t.Fatalf("first pixel=%v, want white", got)
	}
	if got := color.GrayModel.Convert(decoded.At(1, 0)); got != (color.Gray{Y: 0}) {
		t.Fatalf("second pixel=%v, want black", got)
	}
}

func TestTIFFMissingByteCountsRejectsCompressedAndTruncatedStrips(t *testing.T) {
	for _, tc := range []struct {
		name     string
		compress bool
		truncate bool
	}{
		{name: "compressed", compress: true}, {name: "truncated", truncate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := grayTIFF(binary.LittleEndian, 2, 1)
			binary.LittleEndian.PutUint16(data[8:10], 8)
			clear(data[106:122])
			if tc.compress {
				binary.LittleEndian.PutUint16(data[54:56], 5)
			}
			if tc.truncate {
				data = data[:123]
			}
			if img, err := picsetgo.Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}

func TestTIFFRejectsTruncatedData(t *testing.T) {
	data := grayTIFF(binary.LittleEndian, 2, 1)
	for n := 0; n < len(data); n++ {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			if img, err := (Decoder{}).Decode(data[:n]); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}

func TestTIFFEnforcesLimitsBeforeReadingPixels(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height uint32
		message       string
	}{
		{"pixel limit", 10001, 10000, "pixel limit"},
		{"conservative byte limit", 8193, 8192, "byte count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := grayTIFF(binary.LittleEndian, tc.width, tc.height)
			if _, err := stdtiff.DecodeConfig(bytes.NewReader(data)); err != nil {
				t.Fatalf("fixture config: %v", err)
			}
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("err=%v, want %s before reading incomplete raster", err, tc.message)
			}
			seekable, err := Decode(bytes.NewReader(data))
			if err == nil || seekable != nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("seekable err=%v, want %s before reading incomplete raster", err, tc.message)
			}
		})
	}
}

func TestTIFFSignature(t *testing.T) {
	for _, tc := range []struct {
		data string
		want bool
	}{
		{"II\x2a\x00", true}, {"MM\x00\x2a", true},
		{"", false}, {"II\x2a", false}, {"MM\x2a\x00", false},
		{"II\x2b\x00", false}, {"MM\x00\x2b", false}, {"BM\x2a\x00", false},
	} {
		if got := (Decoder{}).Match([]byte(tc.data)); got != tc.want {
			t.Errorf("Match(%q)=%v, want %v", tc.data, got, tc.want)
		}
	}
}

func TestTIFFDecodesFirstPage(t *testing.T) {
	data := grayTIFF(binary.LittleEndian, 2, 1)
	second := grayTIFF(binary.LittleEndian, 2, 1)
	second[122], second[123] = 0xf0, 0x0f
	// Link the first directory to a second directory without a file header.
	binary.LittleEndian.PutUint32(data[118:122], 124)
	binary.LittleEndian.PutUint32(second[78:82], 238) // relocated second strip
	data = append(data, second[8:]...)
	checkTIFFAndPNG(t, data, []color.Color{
		color.NRGBA64{0x1212, 0x1212, 0x1212, 0xffff},
		color.NRGBA64{0xe4e4, 0xe4e4, 0xe4e4, 0xffff},
	})
}

func TestTIFFPropagatesUnsupportedCompression(t *testing.T) {
	data := grayTIFF(binary.LittleEndian, 2, 1)
	binary.LittleEndian.PutUint16(data[54:56], 7) // JPEG-in-TIFF
	if _, err := stdtiff.DecodeConfig(bytes.NewReader(data)); err != nil {
		t.Fatalf("fixture config: %v", err)
	}
	img, err := (Decoder{}).Decode(data)
	if err == nil || img != nil {
		t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
	}
}

func TestCollectionPages(t *testing.T) {
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		a, b := grayTIFF(o, 2, 1), grayTIFF(o, 1, 2)
		o.PutUint32(a[118:], uint32(len(a)+8))
		o.PutUint32(b[78:], uint32(len(a)+122))
		b[122] = 0x87
		data := append(a, b...)
		orig := bytes.Clone(data)
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil || c.Len() != 2 {
			t.Fatalf("expected two pages: %v", err)
		}
		r := new(metadata.Registry)
		if err := r.Register(native.Adapter{}); err != nil {
			t.Fatal(err)
		}
		view := c.WithMetadataRegistry(r)

		m, err := view.Metadata(1)
		if err != nil || m.PageIndex == nil || *m.PageIndex != 1 || m.Height != 2 {
			t.Fatal(m, err)
		}
		img, err := c.Decode(1)
		if err != nil || img.Bounds().Dy() != 2 || img.At(0, 0) != (color.Gray{Y: 0x87}) || !bytes.Equal(data, orig) {
			t.Fatal(img, err)
		}
		var updated bytes.Buffer
		patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Second page"}}}
		if err := view.UpdateMetadata(1, &updated, patch); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, orig) {
			t.Fatal("edit changed the original bytes")
		}
		edited, err := picsetgo.OpenCollectionBytes(updated.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		selected := edited.WithMetadataRegistry(r)
		first, err := selected.GlobalMetadata()
		if err != nil || len(first.Fields[metadata.Title]) != 0 {
			t.Fatal("first page changed", err)
		}
		second, err := selected.Metadata(1)
		if err != nil || !reflect.DeepEqual(second.Fields[metadata.Title], patch[0].Values) {
			t.Fatal("missing second-page title", err)
		}
		for i := range 2 {
			before, err := c.Decode(i)
			if err != nil {
				t.Fatal(err)
			}
			after, err := selected.Decode(i)
			if err != nil || !reflect.DeepEqual(before.Image, after.Image) {
				t.Fatal("changed TIFF pixels", i, err)
			}
		}
		selected.Close()
		edited.Close()
		view.Close()
		c.Close()
		o.PutUint32(data[118:], 8)
		if _, err := picsetgo.OpenCollectionBytes(data); err == nil {
			t.Fatal("cycle")
		}
	}
}

func TestOrientationPerPage(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		page := func(value uint16) []byte {
			data := grayTIFF(order, 2, 1)
			// Replace the optional SamplesPerPixel entry with Orientation.
			order.PutUint16(data[82:], 274)
			order.PutUint16(data[90:], value)
			return data
		}
		a, b := page(6), page(8)
		order.PutUint32(a[118:], uint32(len(a)+8))
		order.PutUint32(b[78:], uint32(len(a)+122))
		data := append(a, b...)
		orig := bytes.Clone(data)
		stored, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		display := stored.AutoOrient(data)
		if display.Bounds().Size() != image.Pt(1, 2) || display.At(0, 0) != stored.At(0, 0) || stored.Bounds().Dx() != 2 || display.Meta["width"] != 1 || stored.Meta["width"] != 2 {
			t.Fatal("wrong full orientation")
		}
		opt := picsetgo.PreviewOptions{AutoOrient: true, MaxWidth: 1, MaxHeight: 2}
		got, err := picsetgo.DecodePreviewBytes(t.Context(), data, opt)
		if err != nil || got.Bounds() != display.Bounds() {
			t.Fatal(got, err)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			got, err := c.Preview(i, opt)
			if err != nil || got.Bounds() != display.Bounds() || got.At(0, 0) != stored.At(i, 0) {
				t.Fatal(i, got, err)
			}
		}
		c.Close()
		if !bytes.Equal(data, orig) {
			t.Fatal("mutated TIFF")
		}
	}
}
