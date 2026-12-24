package all_test

import (
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestBNTXImport(t *testing.T) {
	b := testfixture.BNTX()
	img, err := picsetgo.DecodeBySignature(b)
	if img == nil && err == nil {
		t.Fatal("BNTX not detected")
	}
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "bntx" || color.NRGBAModel.Convert(img.At(34, 32)) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("bad edge block %s %v", img.Format, img.At(34, 32))
	}
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	e := c.Entries()
	if len(e) != 5 || e[4].SourceIndex != 1 || e[4].Name != "clouds" || e[4].Level != 1 || e[4].Width != 3 || e[4].Height != 2 {
		t.Fatalf("entries %+v", e)
	}
	for i := 1; i <= 4; i++ {
		v, err := c.Decode(i)
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(v.At(0, 0)); got != (color.NRGBA{byte(i * 20), 0, 0, 255}) {
			t.Fatalf("entry %d got %v", i, got)
		}
	}
	if _, err := c.DecodeWithLimits(4, picsetgo.DecodeLimits{MaxPixels: 5}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
	m, err := c.Metadata(4)
	if err != nil {
		t.Fatal(err)
	}
	if x := m.Texture; x == nil || x.Platform != "Nintendo Switch" || !x.SRGB || x.MipmapCount != 2 || x.ArraySize != 2 || x.TextureCount != 2 || x.BlockWidth != 6 || x.Swizzle != "rgba" {
		t.Fatalf("metadata %+v", x)
	}
}

func TestBNTXRejectsInvalidInputs(t *testing.T) {
	for _, off := range []int{36, 40, 0x60, 0x100, 0x112, 0x116, 0x11c, 0x124, 0x12c, 0x150, 0x158, 0x160, 0x170, 0x190} {
		b := testfixture.BNTX()
		binary.LittleEndian.PutUint32(b[off:], 0xffffffff)
		if _, err := picsetgo.DecodeBySignature(b); err == nil {
			t.Errorf("accepted corrupt field %#x", off)
		}
	}
}

func TestBNTXBC6H(t *testing.T) {
	b := testfixture.BNTX()
	for off, v := range map[int]uint32{0x11c: 0x1f05, 0x124: 4, 0x128: 4, 0x134: 0} {
		binary.LittleEndian.PutUint32(b[off:], v)
	}
	copy(b[0x400:], []byte{0x83, 0xd0, 0x00, 0xf8, 0xe5, 0xeb, 0x7f, 0xc8, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe})
	img, err := picsetgo.DecodeBySignature(b)
	if img == nil && err == nil {
		t.Fatal("BNTX not detected")
	}
	if err != nil {
		t.Fatal(err)
	}
	checkBC6HReferenceSamples(t, img)
}
