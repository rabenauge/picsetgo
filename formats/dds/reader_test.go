package dds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type selectedRegionReader struct {
	*bytes.Reader
	t                *testing.T
	mipStart, mipEnd int64
	headerEnd        int64
}

func (r *selectedRegionReader) Read(p []byte) (int, error) {
	offset, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	r.check(p, offset)
	return r.Reader.Read(p)
}

func (r *selectedRegionReader) ReadAt(p []byte, offset int64) (int, error) {
	r.check(p, offset)
	return r.Reader.ReadAt(p, offset)
}

func (r *selectedRegionReader) check(p []byte, offset int64) {
	r.t.Helper()
	end := offset + int64(len(p))
	if end > r.headerEnd && (offset < r.mipStart || end > r.mipEnd) {
		r.t.Errorf("read %d..%d outside header and selected mip %d..%d", offset, end, r.mipStart, r.mipEnd)
	}
}

func TestDDSSeekableReaderSkipsOtherLevels(t *testing.T) {
	const prefix = "prefix"
	const base = 32 * 16 * 16
	const second = 16 * 8 * 16
	const third = 8 * 4 * 16
	payload := make([]byte, base+second+third)
	data := buildDX10DDS(128, 64, 98, 1, payload)
	binary.LittleEndian.PutUint32(data[28:32], 3)
	for _, level := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			wanted, err := (Decoder{}).DecodeMipLevel(data, level)
			if err != nil {
				t.Fatal(err)
			}
			start := []int{0, base, base + second}[level]
			size := []int{base, second, third}[level]
			r := &selectedRegionReader{
				Reader: bytes.NewReader(append([]byte(prefix), data...)), t: t,
				headerEnd: int64(len(prefix) + dx10PixelOffset),
				mipStart:  int64(len(prefix) + dx10PixelOffset + start),
				mipEnd:    int64(len(prefix) + dx10PixelOffset + start + size),
			}
			if _, err := r.Seek(int64(len(prefix)), io.SeekStart); err != nil {
				t.Fatal(err)
			}
			var got *picsetgo.Image
			if level == 0 {
				got, err = picsetgo.DecodeReader(r)
			} else {
				got, err = DecodeMipLevel(r, level)
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, wanted) {
				t.Fatalf("streamed level %d differs from byte-slice decode", level)
			}
		})
	}
}

type boundedRequestReader struct{ io.Reader }

func (r boundedRequestReader) Read(p []byte) (int, error) {
	if len(p) > 32*1024 {
		return 0, fmt.Errorf("requested a %d-byte input buffer", len(p))
	}
	return r.Reader.Read(p)
}

func TestDDSStreamBoundsInputBuffer(t *testing.T) {
	const width = 40001
	for _, test := range []struct {
		name string
		data []byte
	}{
		{"blocks", buildDX10DDS(width, 5, 98, 0, make([]byte, 2*((width+3)/4)*16))},
		{"RGB with padding", func() []byte {
			const pitch = width*3 + 90000
			data := buildDDS(width, 2, 24, 0xff0000, 0xff00, 0xff, 0, make([]byte, 2*pitch))
			binary.LittleEndian.PutUint32(data[8:12], ddsdPitch)
			binary.LittleEndian.PutUint32(data[20:24], pitch)
			data[legacyPixelOffset+pitch+2] = 255
			return data
		}()},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := boundedRequestReader{bytes.NewReader(test.data)}
			got, err := Decode(r)
			if err != nil {
				t.Fatal(err)
			}
			want, err := (Decoder{}).Decode(test.data)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("streamed image differs from byte-slice decode, error %v", err)
			}
		})
	}
}

func TestDDSStreamLegacyMipmapAlignment(t *testing.T) {
	for _, padded := range []bool{false, true} {
		payload := make([]byte, 120)
		for level, stride := range []int{9, 3} {
			height := 2 - level
			for y := range height {
				for x := 0; x < stride; x += 3 {
					payload = append(payload, byte(level+1), byte(y+2), byte(x+3))
				}
				if padded {
					payload = append(payload, make([]byte, alignDWORD(stride)-stride)...)
				}
			}
		}
		data := buildDDS(7, 5, 24, 0xff0000, 0xff00, 0xff, 0, payload)
		binary.LittleEndian.PutUint32(data[8:12], ddsdPitch)
		binary.LittleEndian.PutUint32(data[20:24], 24)
		binary.LittleEndian.PutUint32(data[28:32], 3)
		for level := range 3 {
			want, err := (Decoder{}).DecodeMipLevel(data, level)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeMipLevel(iotest.OneByteReader(bytes.NewReader(data)), level)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("level %d, padded %v: streamed image differs, error %v", level, padded, err)
			}
		}
	}
}

func TestDDSSeekableReaderRejectsOversizedInput(t *testing.T) {
	r := io.NewSectionReader(bytes.NewReader(nil), 0, imagelimit.MaxBytes+1)
	if _, err := DecodeMipLevel(r, 0); !errors.Is(err, picsetgo.ErrInputTooLarge) {
		t.Fatalf("oversized input error = %v", err)
	}
}

func TestDDSForwardReaderRejectsOversizedInput(t *testing.T) {
	block := buildDXT1Block(0xf800, 0, [16]uint8{})
	data := buildDXT1DDS(4, 4, block)
	r := io.MultiReader(bytes.NewReader(data), io.LimitReader(zerosReader{}, imagelimit.MaxBytes+1-int64(len(data))))
	if _, err := DecodeMipLevel(r, 0); !errors.Is(err, picsetgo.ErrInputTooLarge) {
		t.Fatalf("oversized input error = %v", err)
	}
}

type zerosReader struct{}

func (zerosReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestDDSStreamBoundsReadsForLegacyMipCandidates(t *testing.T) {
	const width, height = 2047, 257
	const pitch = 6144
	const mipPitch = 3072
	payload := make([]byte, pitch*height+mipPitch*(height/2))
	payload[pitch*height+2] = 255
	data := buildDDS(width, height, 24, 0xff0000, 0xff00, 0xff, 0, payload)
	binary.LittleEndian.PutUint32(data[8:12], ddsdPitch)
	binary.LittleEndian.PutUint32(data[20:24], pitch)
	binary.LittleEndian.PutUint32(data[28:32], 2)
	got, err := DecodeMipLevel(boundedRequestReader{bytes.NewReader(data)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want, err := (Decoder{}).DecodeMipLevel(data, 1)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("streamed mipmap differs from byte-slice decode, error %v", err)
	}
}

func TestDDSStreamPreservesErrorWithLastPixelBytes(t *testing.T) {
	block := buildDXT1Block(0xf800, 0, [16]uint8{})
	data := buildDXT1DDS(4, 4, block)
	cause := errors.New("stream failed with its last bytes")
	r := io.MultiReader(bytes.NewReader(data[:legacyPixelOffset]), &dataErrorReader{data: block, err: cause})
	if _, err := DecodeMipLevel(r, 0); !errors.Is(err, cause) {
		t.Fatalf("DDS error = %v, want %v", err, cause)
	}
}

type dataErrorReader struct {
	data []byte
	err  error
}

func (r *dataErrorReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}
