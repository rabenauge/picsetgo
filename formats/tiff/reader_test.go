package tiff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	stdtiff "golang.org/x/image/tiff"
)

func TestTIFFSeekableReadersSkipLaterPages(t *testing.T) {
	const prefix = "source offset"
	first := grayTIFF(binary.LittleEndian, 2, 1)
	data := withLargeTIFFSecondPage(bytes.Clone(first), 2<<20)
	want, err := (Decoder{}).Decode(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		decode func(io.Reader) (image.Image, error)
	}{
		{"direct", Decode},
		{"registry", func(r io.Reader) (image.Image, error) { return picsetgo.DecodeReader(r) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &firstPageReader{
				Reader: bytes.NewReader(append([]byte(prefix), data...)),
				end:    int64(len(prefix) + len(first)),
			}
			if _, err := r.Seek(int64(len(prefix)), io.SeekStart); err != nil {
				t.Fatal(err)
			}
			got, err := tc.decode(r)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("seekable decode differs from first page, error %v", err)
			}
		})
	}
}

func TestTIFFSeekableReaderEnforcesInputLimit(t *testing.T) {
	data := grayTIFF(binary.LittleEndian, 2, 1)
	src := io.NewSectionReader(bytes.NewReader(data), 0, imagelimit.MaxBytes+1)
	if _, err := picsetgo.DecodeReader(src); !errors.Is(err, picsetgo.ErrInputTooLarge) {
		t.Fatalf("oversized seekable TIFF returned %v", err)
	}
}

func TestTIFFSeekableUnsupportedCompressionSkipsBufferedRetry(t *testing.T) {
	first := grayTIFF(binary.LittleEndian, 2, 1)
	binary.LittleEndian.PutUint16(first[54:56], 7)
	r := &firstPageReader{Reader: bytes.NewReader(withLargeTIFFSecondPage(first, 2<<20)), end: int64(len(first))}
	img, err := picsetgo.DecodeReader(r)
	var unsupported stdtiff.UnsupportedError
	if img != nil || !errors.As(err, &unsupported) || r.readBeyondFirstPage {
		t.Fatalf("unsupported TIFF returned %v, %v, read beyond first page = %v", img, err, r.readBeyondFirstPage)
	}
}

type firstPageReader struct {
	*bytes.Reader
	end                 int64
	readBeyondFirstPage bool
}

func (*firstPageReader) Read([]byte) (int, error) {
	return 0, errors.New("sequential read would buffer the TIFF")
}

func (r *firstPageReader) ReadAt(p []byte, off int64) (int, error) {
	if off+int64(len(p)) > r.end {
		r.readBeyondFirstPage = true
		return 0, errors.New("read beyond the first TIFF page")
	}
	return r.Reader.ReadAt(p, off)
}

func withLargeTIFFSecondPage(first []byte, pageBytes int) []byte {
	order := binary.LittleEndian
	second := grayTIFF(order, 2048, uint32(pageBytes/2048))
	const directorySize = 122 - 8
	order.PutUint32(first[118:122], uint32(len(first)))
	order.PutUint32(second[78:82], uint32(len(first)+directorySize))
	order.PutUint32(second[114:118], uint32(pageBytes))
	data := make([]byte, len(first)+directorySize+pageBytes)
	copy(data, first)
	copy(data[len(first):], second[8:122])
	return data
}
