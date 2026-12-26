package tiff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	native "github.com/rabenauge/picsetgo/metadata/tiff"
)

// Two one-row strips. BitsPerSample fits inline in BigTIFF but requires
// external storage in classic TIFF. Both strip arrays use LONG8.
func bigRGBA(order binary.ByteOrder) []byte {
	const n = 12
	const arrays = 16 + 8 + n*20 + 8
	const pixels = arrays + 32
	b := make([]byte, pixels+16)
	copy(b, "II")
	if order == binary.BigEndian {
		copy(b, "MM")
	}
	order.PutUint16(b[2:], 43)
	order.PutUint16(b[4:], 8)
	order.PutUint64(b[8:], 16)
	order.PutUint64(b[16:], n)
	for i, e := range []struct {
		tag, typ     uint16
		count, value uint64
	}{
		{256, 4, 1, 1}, {257, 16, 1, 2}, {258, 3, 4, 16}, {259, 3, 1, 1},
		{262, 3, 1, 2}, {273, 16, 2, arrays}, {274, 3, 1, 6}, {277, 3, 1, 4},
		{278, 4, 1, 1}, {279, 16, 2, arrays + 16}, {315, 2, 4, 0}, {338, 3, 1, 2},
	} {
		p := b[24+i*20:]
		order.PutUint16(p, e.tag)
		order.PutUint16(p[2:], e.typ)
		order.PutUint64(p[4:], e.count)
		switch e.typ {
		case 2:
			copy(p[12:], "Ada\x00")
		case 3:
			for j := range e.count {
				order.PutUint16(p[12+2*j:], uint16(e.value))
			}
		case 4:
			order.PutUint32(p[12:], uint32(e.value))
		case 16:
			order.PutUint64(p[12:], e.value)
		}
	}
	for i, v := range []uint64{pixels, pixels + 8, 8, 8} {
		order.PutUint64(b[arrays+8*i:], v)
	}
	for i, v := range []uint16{0x1234, 0x5678, 0x9abc, 1, 0xabcd, 0x4321, 0x2345, 0} {
		order.PutUint16(b[pixels+2*i:], v)
	}
	return b
}

func TestBigTIFFStrips(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			b := bigRGBA(order)
			orig := bytes.Clone(b)
			got, err := picsetgo.Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			if got.Format != "tiff" || got.Meta["variant"] != "BigTIFF" || got.Bounds().Size() != image.Pt(1, 2) ||
				got.At(0, 0) != (color.NRGBA64{0x1234, 0x5678, 0x9abc, 1}) || got.At(0, 1) != (color.NRGBA64{0xabcd, 0x4321, 0x2345, 0}) {
				t.Fatal(got)
			}
			for _, r := range []io.Reader{bytes.NewReader(b), struct{ io.Reader }{bytes.NewReader(b)}} {
				img, err := picsetgo.DecodeReader(r)
				if err != nil || !reflect.DeepEqual(got, img) {
					t.Fatal(img, err)
				}
			}
			m, err := (native.Adapter{}).Read(t.Context(), bytes.NewReader(b))
			if err != nil || m.Variant != "BigTIFF" || m.Technical.FormatVersion != "43" ||
				!reflect.DeepEqual(m.Fields[metadata.Authors], []string{"Ada"}) || m.Technical.BitDepth != 16 {
				t.Fatal(m, err)
			}
			c, err := picsetgo.OpenCollectionBytes(b)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			display, err := c.DecodeOriented(0)
			if err != nil || display.Bounds().Size() != image.Pt(2, 1) || display.At(0, 0) != got.At(0, 1) ||
				!reflect.DeepEqual(display.Image, got.AutoOrient(b).Image) {
				t.Fatal(display, err)
			}
			limits := picsetgo.DecodeLimits{MaxDecodedBytes: 15}
			if _, err := c.DecodeWithLimits(0, limits); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatal(err)
			}
			if _, err := picsetgo.DecodeWithLimits(b, limits); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatal(err)
			}
			if !bytes.Equal(b, orig) {
				t.Fatal("input modified")
			}
		})
	}
}

func TestBigTIFFRejectsInvalidRanges(t *testing.T) {
	o := binary.LittleEndian
	for name, pos := range map[string]int{
		"offset size": 4, "reserved": 6, "first directory": 8, "entry count": 16,
		"height": 56, "sample count": 68, "array offset": 136, "strip offset": 272, "strip size": 288,
	} {
		t.Run(name, func(t *testing.T) {
			b := bigRGBA(o)
			if pos < 8 {
				b[pos]++
			} else {
				o.PutUint64(b[pos:], o.Uint64(b[pos:])|1<<32)
			}
			if _, err := picsetgo.Decode(b); err == nil {
				t.Fatal("accepted invalid BigTIFF")
			}
		})
	}
	b := bigRGBA(o)
	for i := range len(b) {
		if _, err := picsetgo.Decode(b[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	o.PutUint64(b[264:], 16)
	if _, err := picsetgo.OpenCollectionBytes(b); err == nil {
		t.Fatal("cyclic IFD")
	}
	r := &firstPageReader{Reader: bytes.NewReader(b), end: int64(len(b))}
	if _, err := picsetgo.DecodeReader(r); err != nil {
		t.Fatalf("first page followed cyclic link: %v", err)
	}
}

func TestBigTIFFHeaderOnly(t *testing.T) {
	b := bigRGBA(binary.LittleEndian)
	// The directory ends before either LONG8 strip array.
	r := &firstPageReader{Reader: bytes.NewReader(b), end: 272}
	cfg, err := DecodeConfig(r)
	if err != nil || r.readBeyondFirstPage || cfg.Width != 1 || cfg.Height != 2 || cfg.ColorModel != color.NRGBA64Model {
		t.Fatal(cfg, err)
	}
	info, err := picsetgo.Identify(b[:272])
	if err != nil || info.Format != "tiff" || info.Width != 1 || info.Height != 2 {
		t.Fatal(info, err)
	}
}

func TestBigTIFFUnsupportedPixelsKeepMetadata(t *testing.T) {
	b := bigRGBA(binary.LittleEndian)
	binary.LittleEndian.PutUint16(b[96:], 7) // JPEG
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Decode(0); err == nil {
		t.Fatal("unexpected JPEG-in-TIFF support")
	}
	m, err := (native.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Technical.Compression != "JPEG" || !reflect.DeepEqual(m.Fields[metadata.Authors], []string{"Ada"}) {
		t.Fatal(m, err)
	}
}
