package tpl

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

func twoTextureFixture() []byte {
	// The descriptor table is relocated, and the mip follows a full 32-byte
	// 8×4 tile even though its base is only 2×2.
	data := make([]byte, 256)
	copy(data, "\x00\x20\xaf\x30")
	binary.BigEndian.PutUint32(data[4:], 2)
	binary.BigEndian.PutUint32(data[8:], 16)
	binary.BigEndian.PutUint32(data[16:], 32)
	binary.BigEndian.PutUint32(data[24:], 68)
	copy(data[32:], []byte{0, 1, 0, 1, 0, 0, 0, 6, 0, 0, 0, 128})
	copy(data[68:], []byte{0, 2, 0, 2, 0, 0, 0, 1, 0, 0, 0, 192})
	data[68+34] = 1
	data[128], data[129], data[160], data[161] = 0x40, 0x50, 0x60, 0x70
	data[192], data[224] = 0x20, 0xa0
	return data
}

func TestOpenAndSelectTextureMip(t *testing.T) {
	data := twoTextureFixture()
	prefix := []byte("embedded TPL: ")
	r := bytes.NewReader(append(bytes.Clone(prefix), data...))
	if _, err := r.Seek(int64(len(prefix)), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	a, err := Open(r)
	if err != nil || a.TextureCount() != 2 {
		t.Fatalf("texture archive: %v, %v", a, err)
	}
	info, err := a.TextureInfo(1)
	if err != nil || info.Width != 2 || info.Height != 2 || info.Format != I8 || info.MipmapCount != 2 {
		t.Fatalf("texture info: %+v, %v", info, err)
	}
	selected, err := a.Decode(1, 1)
	if err != nil || selected.At(0, 0) != (color.NRGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xa0}) || selected.Meta["mipLevel"] != 1 {
		t.Fatalf("selected image: %v, %v", selected, err)
	}
	base, err := picsetgo.DecodeReader(struct{ io.Reader }{bytes.NewReader(data)})
	if err != nil || base.At(0, 0) != (color.NRGBA{R: 0x50, G: 0x60, B: 0x70, A: 0x40}) || base.Meta["textureCount"] != 2 {
		t.Fatalf("registry image: %v, %v", base, err)
	}
	if img, err := a.Decode(2, 0); img != nil || err == nil {
		t.Fatal("accepted invalid texture index")
	}
	if img, err := a.Decode(0, 1); img != nil || err == nil {
		t.Fatal("accepted missing mip")
	}
}

func TestTruncatedTextureAndOverflowingOffsets(t *testing.T) {
	data := twoTextureFixture()
	img, err := DecodeTexture(bytes.NewReader(data[:255]), 1, 1)
	var typed *picsetgo.DecodeError
	if img != nil || !errors.As(err, &typed) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated mip: %v, %v", img, err)
	}
	binary.BigEndian.PutUint32(data[8:], 0xffff_ffff)
	if img, err := picsetgo.Decode(data); img != nil || !errors.As(err, &typed) || typed.Format != "tpl" {
		t.Fatalf("overflowed table: %v, %v", img, err)
	}
}

func TestEncodeTexturesWritesAlignedMipChainAndPalette(t *testing.T) {
	base := image.NewNRGBA(image.Rect(5, 7, 13, 11))
	green := color.NRGBA{G: 255, A: 255}
	base.SetNRGBA(5, 7, green)
	mip := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	mip.SetNRGBA(3, 1, green)
	blue := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	blue.SetNRGBA(0, 0, color.NRGBA{B: 200, A: 100})
	var buf bytes.Buffer
	err := EncodeTextures(&buf, []Texture{
		{Format: C4, PaletteFormat: PaletteRGB5A3, Levels: []image.Image{base, mip}},
		{Format: RGBA8, Levels: []image.Image{blue}, Sampler: &Sampler{WrapS: 1, LODBias: -0.5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	firstHeader := binary.BigEndian.Uint32(data[12:])
	palHeader := binary.BigEndian.Uint32(data[16:])
	paletteOffset := binary.BigEndian.Uint32(data[palHeader+8:])
	textureOffset := binary.BigEndian.Uint32(data[firstHeader+8:])
	if paletteOffset%32 != 0 || textureOffset%32 != 0 || binary.BigEndian.Uint16(data[palHeader:]) != 16 {
		t.Fatalf("palette and texture offsets are %d and %d", paletteOffset, textureOffset)
	}
	a, err := Open(bytes.NewReader(data))
	if err != nil || a.TextureCount() != 2 {
		t.Fatalf("open archive: %v, %v", a, err)
	}
	img, err := a.Decode(0, 1)
	if err != nil || img.Bounds().Size() != image.Pt(4, 2) || img.At(3, 1) != green || img.Meta["minFilter"] != uint32(3) {
		t.Fatalf("indexed mip: %v, %v", img, err)
	}
	img, err = a.Decode(1, 0)
	if err != nil || img.At(0, 0) != blue.At(0, 0) || img.Meta["lodBias"] != -0.5 {
		t.Fatalf("secondary texture: %v, %v", img, err)
	}
}

func TestRejectsInvalidExportDimensionsAndMips(t *testing.T) {
	wrongMip := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	base := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for _, levels := range [][]image.Image{
		{base, wrongMip}, {wrongMip, image.NewNRGBA(image.Rect(0, 0, 1, 1))},
		{image.NewNRGBA(image.Rect(0, 0, 1025, 1))},
	} {
		var output bytes.Buffer
		err := EncodeTextures(&output, []Texture{{Format: RGBA8, Levels: levels}})
		if err == nil || output.Len() != 0 {
			t.Fatalf("invalid layout produced %d bytes and error %v", output.Len(), err)
		}
	}
}

func TestCollectionTextures(t *testing.T) {
	c, err := picsetgo.OpenCollectionBytes(twoTextureFixture())
	if err != nil || c.Len() != 3 {
		t.Fatal(c, err)
	}
	info, _ := c.Info(2)
	img, err := c.Decode(2)
	if err != nil || info.SourceIndex != 1 || info.Level != 1 || img.Meta["mipLevel"] != 1 {
		t.Fatal(info, err)
	}
}
