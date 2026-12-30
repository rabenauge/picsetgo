package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"image"
	"reflect"
	"testing"

	codec "github.com/mrjoshuak/go-jpeg2000"
)

func TestIntegerRounding(t *testing.T) {
	for depth := 9; depth <= 15; depth++ {
		maximum := uint32(1)<<depth - 1
		line := make([]byte, 2*(maximum+1))
		for i := range maximum + 1 {
			binary.BigEndian.PutUint16(line[i*2:], uint16(i*65535/maximum))
		}
		roundSamples(line, depth)
		for i := range maximum + 1 {
			if v := binary.BigEndian.Uint16(line[i*2:]); v != uint16((i*65535+maximum/2)/maximum) {
				t.Fatalf("depth %d value %d became %d", depth, i, v)
			}
		}
	}
}

func TestBlockClassification(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 128, 96))
	for _, format := range []codec.Format{codec.FormatJ2K, codec.FormatJP2} {
		for _, ht := range []bool{false, true} {
			var buf bytes.Buffer
			opts := codec.DefaultOptions()
			opts.Format, opts.HighThroughput, opts.Lossless = format, ht, true
			if err := codec.Encode(&buf, src, opts); err != nil {
				t.Fatal(err)
			}
			h, err := Inspect(buf.Bytes())
			if err != nil || h.standard == ht {
				t.Fatalf("format %v HT %v: %+v %v", format, ht, h, err)
			}
			if standardBlocks(buf.Bytes()[:bytes.Index(buf.Bytes(), []byte{255, 0x90})]) {
				t.Fatal("truncated main header")
			}
		}
	}
}

func TestGuardedCOD(t *testing.T) {
	head := []byte(J2KSignature + "\x00\x02\xff\x52\x00\x0c\x00\x00\x00\x01\x00\x00\x04\x04\x00\x01")
	end := []byte("\xff\x90\x00\x0a")
	if !standardBlocks(append(bytes.Clone(head), end...)) {
		t.Fatal("missed standard COD")
	}
	for _, marker := range []byte{0x50, 0x53, 0x76} {
		if standardBlocks(append(append(bytes.Clone(head), 255, marker, 0, 2), end...)) {
			t.Fatalf("accepted marker %x", marker)
		}
	}
	head[len(head)-2] = 0x40
	if standardBlocks(append(head, end...)) {
		t.Fatal("accepted HT coding style")
	}
}

func TestIntegerDecodeMatchesPlanes(t *testing.T) {
	for _, src := range []image.Image{
		image.NewGray16(image.Rect(0, 0, 131, 95)),
		image.NewNRGBA64(image.Rect(0, 0, 131, 95)),
	} {
		switch v := src.(type) {
		case *image.Gray16:
			for i := range v.Pix {
				v.Pix[i] = byte(i*51 + i/7)
			}
		case *image.NRGBA64:
			for i := range v.Pix {
				v.Pix[i] = byte(i*11 + i/5)
			}
		}
		for _, depth := range []int{9, 12, 15} {
			for _, lossless := range []bool{false, true} {
				var buf bytes.Buffer
				opts := codec.DefaultOptions()
				opts.Format, opts.Precision, opts.Lossless = codec.FormatJ2K, depth, lossless
				if err := codec.Encode(&buf, src, opts); err != nil {
					t.Fatal(err)
				}
				data := buf.Bytes()
				h, err := Inspect(data)
				if err != nil || h.BitDepth != depth || !h.standard {
					t.Fatalf("depth %d: %+v %v", depth, h, err)
				}
				got, err := h.Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := h.planes(data)
				if err != nil {
					t.Fatal(err)
				}
				want := render(raw, depth, false, false)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("%T, depth %d lossless=%t differs from full precision", src, depth, lossless)
				}
			}
		}
	}
}

func TestPackedSamplesMatchPlanes(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 97, 65))
	for i := range src.Pix {
		src.Pix[i] = byte(i*13 + i/11)
	}
	for _, depth := range []int{1, 2, 3, 4, 5, 6, 7, 8, 12, 15} {
		var buf bytes.Buffer
		opts := codec.DefaultOptions()
		opts.Format, opts.Precision, opts.Lossless = codec.FormatJ2K, depth, true
		if err := codec.Encode(&buf, src, opts); err != nil {
			t.Fatal(err)
		}
		data := buf.Bytes()
		h, err := Inspect(data)
		if err != nil || h.BitDepth != depth || h.Components != 4 {
			t.Fatalf("depth %d: %+v %v", depth, h, err)
		}
		h.associated = depth >= 8
		got, err := h.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := h.planes(data)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, render(raw, depth, h.associated, false)) {
			t.Errorf("depth %d changed pixels", depth)
		}
	}
}
