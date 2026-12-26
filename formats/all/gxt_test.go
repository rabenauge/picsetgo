package all_test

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
	"github.com/rabenauge/picsetgo/formats/gxt"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	meta "github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestGXTCollection(t *testing.T) {
	b := testfixture.GXT()
	original := bytes.Clone(b)
	info, err := picsetgo.Identify(b)
	if err != nil || info.Format != "gxt" || info.Width != 4 || info.Height != 4 {
		t.Fatal(info, err)
	}
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	entries := c.Entries()
	if len(entries) != 6 {
		t.Fatal(entries)
	}
	for _, tc := range []struct {
		i, tex, level, x, y int
		want                color.NRGBA
	}{
		{0, 0, 0, 0, 0, color.NRGBA{1, 2, 3, 0}},
		{0, 0, 0, 0, 1, color.NRGBA{4, 5, 6, 127}},
		{0, 0, 0, 1, 0, color.NRGBA{7, 8, 9, 255}},
		{1, 1, 0, 2, 1, color.NRGBA{70, 80, 90, 255}},
		{2, 1, 1, 0, 0, color.NRGBA{11, 22, 33, 44}},
		{3, 2, 0, 0, 0, color.NRGBA{255, 0, 0, 255}},
		{3, 2, 0, 4, 0, color.NRGBA{0, 255, 0, 255}},
		{4, 2, 1, 0, 1, color.NRGBA{0, 0, 255, 255}},
		{5, 2, 2, 1, 0, color.NRGBA{255, 255, 255, 255}},
	} {
		e := entries[tc.i]
		if e.SourceIndex != tc.tex || e.Level != tc.level || (e.Kind == picsetgo.EntryMipLevel) != (tc.level != 0) {
			t.Fatal(e)
		}
		img, err := c.Decode(tc.i)
		if err != nil || img.Bounds().Size() != image.Pt(e.Width, e.Height) {
			t.Fatal(e, img, err)
		}
		if got := img.At(tc.x, tc.y); got != tc.want {
			t.Errorf("%v at %d,%d = %v want %v", e, tc.x, tc.y, got, tc.want)
		}
		direct, err := gxt.DecodeTexture(bytes.NewReader(b), tc.tex, tc.level)
		if err != nil || !reflect.DeepEqual(direct, img) {
			t.Fatal(direct, err)
		}
		m, err := c.Metadata(tc.i)
		if err != nil || m.Texture == nil || m.Texture.Platform != "PlayStation Vita" || m.Texture.TextureCount != 3 || m.Texture.NativeFlags["textureIndex"] != uint32(tc.tex) {
			t.Fatal(m, err)
		}
		if tc.tex == 0 && (m.Texture.PaletteCount != 2 || m.Texture.PaletteEntries != 32 || m.Texture.NativeFlags["paletteIndex"] != 1) || tc.tex == 2 && (m.Texture.GPUCompression != "BC1" || len(m.Texture.MipmapLevels) != 3) {
			t.Fatal(m.Texture)
		}
		snapshot, err := decoded.FromImage(img)
		if err != nil || !reflect.DeepEqual(snapshot.Texture, m.Texture) {
			t.Fatal(snapshot.Texture, m.Texture, err)
		}
	}
	if !bytes.Equal(b, original) {
		t.Fatal("modified input")
	}
	if _, err := c.DecodeWithLimits(3, picsetgo.DecodeLimits{MaxPixels: 31}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}

func TestGXTReaders(t *testing.T) {
	b := testfixture.GXT()
	cfg, err := gxt.DecodeConfig(bytes.NewBuffer(b[:64]))
	if err != nil || cfg.Width != 4 {
		t.Fatal(cfg, err)
	}
	for _, r := range []io.Reader{bytes.NewReader(b), bytes.NewBuffer(b)} {
		img, err := picsetgo.DecodeReader(r)
		if err != nil || img.Format != "gxt" || img.At(0, 1) != (color.NRGBA{4, 5, 6, 127}) {
			t.Fatal(img, err)
		}
	}
	key, err := meta.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
	if err != nil || key != "gxt" {
		t.Fatal(key, err)
	}
	reg, err := meta.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	m, err := reg.Read(t.Context(), key, bytes.NewBuffer(b[:64]))
	if err != nil || m.Texture.PaletteEntries != 32 || m.Technical.MIMEType != "image/x-gxt" {
		t.Fatal(m, err)
	}
}

func TestGXTInvalid(t *testing.T) {
	for _, off := range []int{4, 8, 12, 16, 20, 24, 32, 36, 40, 48, 52, 56, 60} {
		b := testfixture.GXT()
		binary.LittleEndian.PutUint32(b[off:], 0xffffffff)
		if _, err := picsetgo.Decode(b); err == nil {
			t.Errorf("accepted invalid field at %d", off)
		}
	}
	b := testfixture.GXT()
	for _, i := range []int{4, 31, 63, 127, 192, len(b) - 1} {
		if _, err := picsetgo.Decode(b[:i]); err == nil {
			t.Errorf("accepted truncation at %d", i)
		}
	}
	for _, p := range [][2]int{{-1, 0}, {3, 0}, {0, 1}, {1, -1}, {1, 2}, {2, 3}} {
		if _, err := gxt.DecodeTexture(bytes.NewReader(b), p[0], p[1]); err == nil {
			t.Error(p)
		}
	}
}
