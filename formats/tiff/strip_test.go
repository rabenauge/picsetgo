package tiff

import (
	"bytes"
	"encoding/binary"
	"image"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	stdtiff "golang.org/x/image/tiff"
)

func TestPackedStrip(t *testing.T) {
	rect := image.Rect(0, 0, 259, 257)
	for _, associated := range []bool{false, true} {
		for _, compression := range []stdtiff.CompressionType{stdtiff.Uncompressed, stdtiff.Deflate} {
			src := image.NewNRGBA(rect)
			for i := range src.Pix {
				src.Pix[i] = byte(i*11 + i/4)
			}
			copy(src.Pix, []byte{211, 77, 5, 0})
			var input image.Image = src
			if associated {
				input = (*image.RGBA)(src)
			}
			var buf bytes.Buffer
			if err := stdtiff.Encode(&buf, input, &stdtiff.Options{Compression: compression}); err != nil {
				t.Fatal(err)
			}
			data := buf.Bytes()
			cfg, err := stdtiff.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			want, err := stdtiff.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			got, err := packedStrip(bytes.NewReader(data), cfg)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("packed %T %v: got %T, %v", input, compression, got, err)
			}
			if _, err := (Decoder{}).decodeImage(bytes.NewReader(data), picsetgo.DecodeLimits{MaxDecodedBytes: len(src.Pix) - 1}); err == nil {
				t.Fatal("ignored raster budget")
			}
			if compression == stdtiff.Deflate {
				// The encoder writes one strip beginning at byte 8. Corrupt its
				// final Adler-32 byte while leaving the dimensions intact.
				size := stripEntry(t, data, 279)[8:]
				data[8+binary.LittleEndian.Uint32(size)-1] ^= 1
				if _, err := packedStrip(bytes.NewReader(data), cfg); err == nil {
					t.Fatal("accepted corrupt checksum")
				}
			} else {
				// Reuse ResolutionUnit (SHORT 2) for the horizontal
				// predictor, keeping entries in ascending tag order.
				binary.LittleEndian.PutUint16(stripEntry(t, data, 296), 317)
				want, err = stdtiff.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				got, err = packedStrip(bytes.NewReader(data), cfg)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("horizontal predictor %T: %v", input, err)
				}
				binary.LittleEndian.PutUint16(stripEntry(t, data, 278)[8:], 1)
				if img, err := packedStrip(bytes.NewReader(data), cfg); img != nil || err != nil {
					t.Fatal("claimed multiple strips")
				}
			}
		}
	}
}

func stripEntry(t *testing.T, data []byte, tag uint16) []byte {
	t.Helper()
	order, offset := firstTIFFDirectory(data)
	p := data[offset:]
	for i := range int(order.Uint16(p)) {
		e := p[2+i*12:]
		if order.Uint16(e) == tag {
			return e[:12]
		}
	}
	t.Fatalf("missing tag %d", tag)
	return nil
}
