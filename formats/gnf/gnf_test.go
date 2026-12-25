package gnf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// Build descriptors directly, independently of the encoder.
func fixture(desc ...[8]uint32) []byte {
	size := 256
	for _, d := range desc {
		size += int(d[7])
	}
	b := make([]byte, size)
	copy(b, "GNF \xf8\x00\x00\x00\x02\x00\x08")
	b[9] = byte(len(desc))
	binary.LittleEndian.PutUint32(b[12:], uint32(size))
	for i, d := range desc {
		for j, w := range d {
			binary.LittleEndian.PutUint32(b[16+i*32+j*4:], w)
		}
	}
	return b
}

func TestExportTiles(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, -2, 14, 7))
	for i := range src.Pix {
		src.Pix[i] = byte(i * 19)
	}
	src.SetNRGBA(11, -1, color.NRGBA{255, 0, 45, 0})
	var out bytes.Buffer
	if err := Encode(&out, src); err != nil {
		t.Fatal(err)
	}
	b := out.Bytes()
	want := fixture([8]uint32{0, 0x24a00008, 0x7002000a, 0x94d00fac, 15 << 13, 0, 0, 1024})
	if len(b) != len(want) || !bytes.Equal(b[:256], want[:256]) {
		t.Fatalf("header %x", b[:48])
	}
	if !bytes.Equal(b[256+66*4:256+67*4], []byte{255, 0, 45, 0}) {
		t.Fatal("incorrect tile or alpha")
	}
	got, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Image.(*image.NRGBA).Pix, src.Pix) {
		t.Error("pixels changed")
	}
	if _, err := (Decoder{}).DecodeLimited(b, picsetgo.DecodeLimits{MaxWidth: 10}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}

func TestTextureSelection(t *testing.T) {
	b := fixture([8]uint32{0, 0x00a00008, 0x70000001, 0x94d00f2e, 7 << 13, 0, 0, 256},
		[8]uint32{256, 0x02300008, 0x7001c007, 0x96d10fac, 31 << 13, 0, 0, 1024})
	copy(b[256:], []byte{3, 2, 1, 77})
	copy(b[1024:], []byte{0, 248})
	first, err := Decode(bytes.NewReader(b))
	if err != nil || first.At(0, 0) != (color.NRGBA{1, 2, 3, 77}) {
		t.Fatal(first, err)
	}
	entries, err := (Decoder{}).CollectionEntries(b)
	if err != nil || len(entries) != 3 || entries[2].Info.Width != 4 {
		t.Fatal(entries, err)
	}
	last, err := entries[2].Decode(picsetgo.DecodeLimits{})
	if err != nil || last.At(3, 3) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatal(last, err)
	}
	if _, err := DecodeTexture(bytes.NewReader(b), 1, 2); err == nil {
		t.Fatal("bad mip level accepted")
	}
}

func TestGNFValidation(t *testing.T) {
	b := fixture([8]uint32{0, 0x00a00008, 0x70000001, 0x94d00fac, 7 << 13, 0, 0, 256})
	for _, off := range []int{4, 8, 9, 12, 16, 22, 29, 30, 31, 34, 44} {
		bad := bytes.Clone(b)
		bad[off] ^= 0xff
		if _, err := (Decoder{}).Decode(bad); err == nil {
			t.Errorf("accepted corruption at %d", off)
		}
	}
	for i := range b {
		if _, err := (Decoder{}).Decode(b[:i]); err == nil {
			t.Fatalf("truncated at %d", i)
		}
	}
	if err := Encode(io.Discard, &image.NRGBA{Rect: image.Rect(0, 0, 16385, 1)}); err == nil {
		t.Fatal("oversize accepted")
	}
}

func TestCubeMipsAndBC(t *testing.T) {
	// Six visible faces, eight stored slices per padded mip.
	b := fixture([8]uint32{0, 0x00a00008, 0x7001c007, 0xb6d10fac, 7 << 13, 5 << 13, 0, 4096})
	copy(b[256+13*256:], []byte{123, 45, 67, 255})
	got, err := DecodeFace(bytes.NewReader(b), 0, 5, 1)
	if err != nil || got.At(0, 0) != (color.NRGBA{123, 45, 67, 255}) {
		t.Fatal(got, err)
	}
	if _, err := DecodeFace(bytes.NewReader(b), 0, 6, 0); err == nil {
		t.Fatal("exposed padding")
	}
	for id := uint32(35); id <= 41; id++ {
		blockBytes := uint32(16)
		if id == 35 || id == 38 {
			blockBytes = 8
		}
		data := fixture([8]uint32{0, id<<20 | 8, 0x70010008, 0x94d00fac, 31 << 13, 0, 0, 64 * blockBytes})
		img, err := Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Size() != image.Pt(9, 5) {
			t.Fatalf("format %d: %v", id, err)
		}
		if _, ok := img.(*FloatImage); ok != (id == 40) {
			t.Fatalf("incorrect HDR type for %d", id)
		}
	}
}

func TestLinearAndMipExport(t *testing.T) {
	b := fixture([8]uint32{0, 0x00a00008, 0x70004001, 0x94800fac, 63 << 13, 0, 0, 512})
	copy(b[512:], []byte{3, 4, 5, 128})
	got, err := Decode(bytes.NewReader(b))
	if err != nil || got.At(0, 1) != (color.NRGBA{3, 4, 5, 128}) {
		t.Fatal(got, err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, 17, 9))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	var dst bytes.Buffer
	enc := Encoder{}
	opts := &EncodeOptions{Mipmaps: 4, SRGB: new(false)}
	if err := enc.Encode(&dst, &picsetgo.Image{Image: src}, opts); err != nil {
		t.Fatal(err)
	}
	if dst.Len() != 256+2048+512+3*256 {
		t.Fatal(dst.Len())
	}
	for i := range 5 {
		m, err := DecodeTexture(bytes.NewReader(dst.Bytes()), 0, i)
		if err != nil || m.Meta["sRGB"] != false || m.At(0, 0) != (color.NRGBA{255, 255, 255, 255}) {
			t.Fatal(i, m, err)
		}
	}
	opts.Mipmaps++
	if err := enc.Encode(io.Discard, &picsetgo.Image{Image: src}, opts); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatal(err)
	}
}
