package bntx_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/bntx"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func TestEncodeBNTX(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-4, 7, 37, 44)).SubImage(image.Rect(-3, 9, 32, 42)).(*image.NRGBA)
	for y := range 33 {
		for x := range 35 {
			src.SetNRGBA(x-3, y+9, color.NRGBA{byte(x * 7), byte(y * 3), byte(x + y + 1), byte((x + y) * 8)})
		}
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "bntx", nil)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	str := int(le.Uint16(data[22:]))
	dict := int(le.Uint64(data[56:]))
	info := int(le.Uint64(data[le.Uint64(data[40:]):]))
	payload := int(le.Uint64(data[48:]))
	reloc := int(le.Uint32(data[24:]))
	if int(le.Uint32(data[28:])) != len(data) || le.Uint32(data[8:]) != 0x40000 || (payload+16)%4096 != 0 || reloc%4096 != 0 {
		t.Fatal("invalid header or alignment")
	}
	for off, key := range map[int]string{0: "BNTX", 32: "NX  ", str: "_STR", dict: "_DIC", info: "BRTI", payload: "BRTD", reloc: "_RLT"} {
		if string(data[off:off+4]) != key {
			t.Fatalf("missing %s at %x", key, off)
		}
	}
	if str+int(le.Uint32(data[str+4:])) != info || info+int(le.Uint32(data[info+4:])) != payload || int(le.Uint32(data[payload+8:])) != reloc-payload {
		t.Fatal("invalid BNTX block chain")
	}
	if le.Uint64(data[dict+32:]) != le.Uint64(data[info+96:]) || le.Uint32(data[reloc+8:]) != 2 {
		t.Fatal("invalid dictionary or relocation sections")
	}
	m, err := (texture.BNTXAdapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || !m.Texture.SRGB || m.Texture.TextureFormat != "RGBA8_UNORM" || m.Texture.NativeFlags["tileMode"] != 0 || m.Texture.Name == "" {
		t.Fatal(m, err)
	}
	img, err := bntx.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for y := range 33 {
		for x := range 35 {
			if img.At(x, y) != src.At(x-3, y+9) {
				t.Fatalf("changed pixel %d,%d", x, y)
			}
		}
	}
}

func TestBNTXMipExport(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, -1, 6, 0))
	src.SetNRGBA(3, -1, color.NRGBA{0, 0, 0, 255})
	src.SetNRGBA(4, -1, color.NRGBA{255, 0, 0, 255})
	src.SetNRGBA(5, -1, color.NRGBA{0, 255, 255, 0})
	for _, srgb := range []bool{false, true} {
		opts := &bntx.EncodeOptions{Name: "Tür", Mipmaps: 1, SRGB: &srgb}
		data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "bntx", &picsetgo.EncodeOptions{FormatOptions: opts})
		if err != nil {
			t.Fatal(err)
		}
		img, err := bntx.DecodeTexture(bytes.NewReader(data), 0, 1)
		if err != nil {
			t.Fatal(err)
		}
		red := byte(128)
		if srgb {
			red = 188
		}
		if img.Bounds() != image.Rect(0, 0, 1, 1) || img.At(0, 0) != (color.NRGBA{red, 0, 0, 170}) || img.Meta["sRGB"] != srgb || img.Meta["textureName"] != "Tür" {
			t.Fatal(img.Meta, img.At(0, 0))
		}
		var single bytes.Buffer
		if err := bntx.Encode(&single, img); err != nil {
			t.Fatal(err)
		}
		m, err := (texture.BNTXAdapter{}).Read(t.Context(), &single)
		if err != nil || m.Texture.Name != "Tür" || m.Texture.SRGB != srgb || m.Texture.MipmapCount != 1 {
			t.Fatal(m, err)
		}
	}
}

func TestBNTXExportPreview(t *testing.T) {
	b := testfixture.BNTX()
	binary.LittleEndian.PutUint32(b[0x11c:], 0x1f05)
	binary.LittleEndian.PutUint32(b[0x124:], 4)
	binary.LittleEndian.PutUint32(b[0x128:], 4)
	img, err := bntx.DecodeTexture(bytes.NewReader(b), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	data, err := picsetgo.EncodeBytes(img, "bntx", nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := (texture.BNTXAdapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || !m.Texture.SRGB {
		t.Fatalf("expected tone-mapped sRGB preview, got %+v %v", m, err)
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestBNTXExportLimits(t *testing.T) {
	var buf bytes.Buffer
	enc := bntx.Encoder{}
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 3, 2))}
	for _, opts := range []any{1, &bntx.EncodeOptions{Mipmaps: -1}, &bntx.EncodeOptions{Mipmaps: 2}, &bntx.EncodeOptions{Name: "a\x00b"}, &bntx.EncodeOptions{Name: strings.Repeat("x", 4097)}, &bntx.EncodeOptions{Name: "\xff"}} {
		if err := enc.Encode(&buf, img, opts); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || buf.Len() != 0 {
			t.Fatal(err, buf.Len())
		}
	}
	for _, src := range []image.Image{nil, (*image.NRGBA)(nil), &image.Gray{}, &image.Gray{Rect: image.Rect(0, 0, 16385, 1)}, &image.Gray{Rect: image.Rect(0, 0, 10001, 10000)}} {
		if err := bntx.Encode(&buf, src); err == nil || buf.Len() != 0 {
			t.Fatal(err, buf.Len())
		}
	}
	if err := bntx.Encode(shortWriter{}, img); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if err := bntx.Encode((*bytes.Buffer)(nil), img); err == nil {
		t.Fatal("accepted nil writer")
	}
}

// Validate the runtime pointers independently of the decoder, which reads
// file offsets directly and does not apply the Switch relocation table.
func TestBNTXRelocations(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 320, 320))
	img := &picsetgo.Image{Image: src}
	data, err := picsetgo.EncodeBytes(img, "bntx", &picsetgo.EncodeOptions{FormatOptions: &bntx.EncodeOptions{Mipmaps: 8}})
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	readPtr := func(off int) int { return int(le.Uint64(data[off:])) }
	table, dict := readPtr(40), readPtr(56)
	info := readPtr(table)
	levels := readPtr(info + 112)
	expected := map[int]int{40: 0, 56: 0, 64: 0, table: 0, dict + 16: 0, dict + 32: 0, info + 96: 0, info + 104: 0, info + 112: 0, info + 128: 0, info + 136: 0, 48: 1}
	for i := range 9 {
		expected[levels+i*8] = 1
	}
	r := data[le.Uint32(data[24:]):]
	for section := range 2 {
		s := r[16+24*section:]
		start, size := int(le.Uint32(s[8:])), int(le.Uint32(s[12:]))
		first, count := int(le.Uint32(s[16:])), int(le.Uint32(s[20:]))
		for i := range count {
			e := r[64+8*(first+i):]
			off := int(le.Uint32(e))
			for range le.Uint16(e[4:]) {
				for range e[6] {
					ptr := readPtr(off)
					if want, ok := expected[off]; !ok || want != section || ptr < start || ptr >= start+size {
						t.Fatalf("section %d invalid relocation at %#x -> %#x", section, off, ptr)
					}
					delete(expected, off)
					off += 8
				}
				off += 8 * int(e[7])
			}
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing relocations %v", expected)
	}
}
