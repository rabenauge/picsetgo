package blp_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/blp"
	_ "github.com/rabenauge/picsetgo/formats/stdimage"
)

// Keep the smaller level before the base level, with padding between both.
func indexedBLP(version string) (data []byte, table int) {
	table = 20
	if version == "BLP1" {
		table = 28
	}
	palette := table + 128
	small := palette + 1024
	base := small + 7
	data = make([]byte, base+4)
	copy(data, version)
	put := func(offset, value int) { binary.LittleEndian.PutUint32(data[offset:], uint32(value)) }
	put(4, 1)
	if version == "BLP2" {
		data[8] = 1
	}
	put(12, 4)
	put(16, 1)
	put(table, base)
	put(table+64, 4)
	put(table+4, small)
	put(table+68, 2)
	copy(data[palette:], []byte{30, 20, 10, 0, 40, 50, 60, 0})
	copy(data[small:], []byte{1, 0})
	return data, table
}

func TestIndexedContainer(t *testing.T) {
	for _, version := range []string{"BLP1", "BLP2"} {
		t.Run(version, func(t *testing.T) {
			data, table := indexedBLP(version)
			cfg, name, err := image.DecodeConfig(bytes.NewReader(data[:table+128]))
			if err != nil || name != "blp" || cfg.Width != 4 || cfg.Height != 1 {
				t.Fatalf("DecodeConfig = %+v, %q, %v", cfg, name, err)
			}
			img, name, err := image.Decode(bytes.NewReader(data))
			if err != nil || name != "blp" || img.At(0, 0) != (color.NRGBA{10, 20, 30, 255}) {
				t.Fatalf("Decode = %v, %q, %v", img, name, err)
			}
			stream := struct{ io.Reader }{bytes.NewReader(data)}
			for _, r := range []io.Reader{bytes.NewReader(data), stream} {
				mip, err := blp.DecodeMipLevel(r, 1)
				if err != nil {
					t.Fatal(err)
				}
				if mip.Meta["version"] != version || mip.Meta["pixelFormat"] != "Paletted" ||
					mip.Meta["mipmapLevel"] != 1 || mip.Meta["mipmapCount"] != 2 ||
					mip.Bounds() != image.Rect(0, 0, 2, 1) || mip.At(0, 0) != (color.NRGBA{60, 50, 40, 255}) {
					t.Errorf("selected mip bounds %v, pixel %v, metadata %v", mip.Bounds(), mip.At(0, 0), mip.Meta)
				}
			}
		})
	}
}

func TestInvalidContainer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		offset, value int
		trim, level   int
	}{
		{name: "unknown type", offset: 4, value: 9},
		{name: "bad dimensions", offset: 12, value: 0x7fffffff},
		{name: "palette overlap", offset: 20, value: 148},
		{name: "missing base", offset: 84},
		{name: "undersized raster", offset: 84, value: 3},
		{name: "offset beyond end", offset: 24, value: 9999},
		{name: "truncated base", trim: 1},
		{name: "missing mip", level: 2},
		{name: "negative mip", level: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, _ := indexedBLP("BLP2")
			if tc.offset != 0 {
				binary.LittleEndian.PutUint32(data[tc.offset:], uint32(tc.value))
			}
			_, err := blp.DecodeMipLevel(bytes.NewReader(data[:len(data)-tc.trim]), tc.level)
			var decodeErr *picsetgo.DecodeError
			if !errors.As(err, &decodeErr) || decodeErr.Format != "blp" {
				t.Errorf("DecodeMipLevel returned %v", err)
			}
		})
	}
}

func TestConfigRejectsMipmapInPalette(t *testing.T) {
	for _, version := range []string{"BLP1", "BLP2"} {
		data, table := indexedBLP(version)
		binary.LittleEndian.PutUint32(data[table:], uint32(table+128))
		if _, err := blp.DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Errorf("%s DecodeConfig accepted offset inside palette", version)
		}
	}
}

func TestCollectionMip(t *testing.T) {
	data, _ := indexedBLP("BLP2")
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(1)
	if err != nil || info.Kind != picsetgo.EntryMipLevel || info.Level != 1 {
		t.Fatal(info, err)
	}
	img, err := c.Decode(1)
	if err != nil || img.Bounds().Size() != image.Pt(info.Width, info.Height) {
		t.Fatal(img, err)
	}
}
