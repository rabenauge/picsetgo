package all_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/bflim"
	"github.com/rabenauge/picsetgo/formats/gtx"
	"github.com/rabenauge/picsetgo/formats/txtr"
	"github.com/rabenauge/picsetgo/formats/xtx"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	meta "github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestNintendoTextures(t *testing.T) {
	r, err := meta.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, platform, pixel string
		b                    []byte
		w, h                 int
		point                image.Point
		at                   color.NRGBA
		count                int
	}{
		{"gtx", "Wii U", "RGBA8", testfixture.GTX(), 8, 8, image.Pt(0, 1), color.NRGBA{3, 2, 1, 4}, 3},
		{"bflim", "Wii U", "RGBA8", testfixture.BFLIM(), 32, 16, image.Pt(8, 0), color.NRGBA{16, 0, 0, 0}, 1},
		{"xtx", "Nintendo Switch", "RGBA8", testfixture.XTX(), 17, 9, image.Pt(16, 8), color.NRGBA{55, 66, 77, 88}, 2},
		{"txtr", "GameCube/Wii", "C4", testfixture.TXTR(), 8, 8, image.Pt(1, 0), color.NRGBA{0, 0, 0, 255}, 2},
	} {
		t.Run(tc.key, func(t *testing.T) {
			b := tc.b
			orig := bytes.Clone(b)
			info, err := picsetgo.Identify(b)
			if err != nil || info.Format != tc.key || info.Width != tc.w || info.Height != tc.h {
				t.Fatal(info, err)
			}
			first := color.NRGBA{17, 34, 51, 128}
			if tc.key == "txtr" {
				first = color.NRGBA{0, 255, 0, 255}
			}
			for _, src := range []io.Reader{bytes.NewReader(b), bytes.NewBuffer(b)} {
				img, err := picsetgo.DecodeReader(src)
				if err != nil || img.Format != tc.key || img.At(0, 0) != first || img.At(tc.point.X, tc.point.Y) != tc.at {
					t.Fatal(img, err)
				}
			}
			key, err := meta.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
			if err != nil || key != tc.key {
				t.Fatal(key, err)
			}
			for _, src := range []io.Reader{bytes.NewReader(b), bytes.NewBuffer(b)} {
				m, err := r.Read(t.Context(), key, src)
				if err != nil || m.Texture == nil || m.Texture.TextureFormat != tc.pixel || m.Texture.Platform != tc.platform || m.Technical.MIMEType != info.MimeType {
					t.Fatal(m, err)
				}
			}
			if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: tc.w*tc.h*4 - 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatal(err)
			}
			if tc.count > 1 {
				c, err := picsetgo.OpenCollectionBytes(b)
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				i := tc.count - 1
				entries := c.Entries()
				if len(entries) != tc.count || entries[i].Level != 1 || entries[i].Kind != picsetgo.EntryMipLevel {
					t.Fatal(entries)
				}
				img, err := c.Decode(i)
				if err != nil || img.At(0, 0) != (color.NRGBA{255, 0, 0, 255}) || img.Bounds().Size() != image.Pt(tc.w/2, tc.h/2) {
					t.Fatal(img, err)
				}
				m, err := c.Metadata(i)
				if err != nil || m.Texture.MipmapCount != 2 {
					t.Fatal(m, err)
				}
				if tc.key == "gtx" && (m.Texture.TextureCount != 2 || !m.Texture.SRGB || m.Texture.GPUCompression != "BC1") {
					t.Fatal(m.Texture)
				}
				if tc.key == "txtr" && (m.Texture.PaletteEntries != 16 || m.Texture.PaletteFormat != "RGB565") {
					t.Fatal(m.Texture)
				}
				snap, err := decoded.FromImage(img)
				if err != nil || !reflect.DeepEqual(snap.Texture, m.Texture) {
					t.Fatal(snap.Texture, m.Texture, err)
				}
				if _, err := c.DecodeWithLimits(i, picsetgo.DecodeLimits{MaxPixels: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(b, orig) {
				t.Fatal("modified input")
			}
		})
	}
}

func TestNintendoInvalidTextures(t *testing.T) {
	for _, tc := range []struct {
		key    string
		b      []byte
		fields []int
	}{
		{"gtx", testfixture.GTX(), []int{4, 8, 16, 36, 52, 68, 80, 84, 88, 96, 112, 124, 132 + 64}},
		{"xtx", testfixture.XTX(), []int{4, 8, 20, 24, 32, 52, 64, 72, 80, 84, 99, 160, 180, 188}},
		{"txtr", testfixture.TXTR(), []int{3, 5, 8, 12, 16, 18}},
		{"bflim", testfixture.BFLIM(), []int{2052, 2054, 2060, 2064, 2072, 2076, 2082, 2083, 2084}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			for _, i := range tc.fields {
				b := bytes.Clone(tc.b)
				b[i] = 255
				if img, err := picsetgo.Decode(b); err == nil && img.Format == tc.key {
					t.Errorf("accepted corrupt field %d", i)
				}
			}
			for i := range len(tc.b) {
				if img, err := picsetgo.Decode(tc.b[:i]); err == nil && img.Format == tc.key {
					// GTX can end after any complete texture.
					if tc.key != "gtx" || i != 544 && i != 836 {
						t.Fatalf("accepted truncation at %d", i)
					}
				}
			}
		})
	}
}

func TestNintendoPixelFormats(t *testing.T) {
	for _, tc := range []struct {
		id    uint32
		block string
		pixel color.Color
	}{
		{0x3c, "1f00", color.NRGBA{255, 0, 0, 255}},
		{0x39, "2143", color.NRGBA{17, 34, 51, 68}},
		{0x3d, "ff030080", color.NRGBA64{65535, 0, 0, 43690}},
		{0x43, "0a0000000000000000f8000000000000", color.NRGBA{255, 0, 0, 170}},
		{0x4d, "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}},
		{0x79, "fcfdffffffffffff00000000ffffffff", color.NRGBA{0, 0, 255, 255}},
	} {
		b := testfixture.XTX()
		o := binary.LittleEndian
		o.PutUint32(b[64:], 4)
		o.PutUint32(b[68:], 4)
		o.PutUint32(b[80:], tc.id)
		block, err := hex.DecodeString(tc.block)
		if err != nil {
			t.Fatal(err)
		}
		copy(b[512:], block)
		img, err := picsetgo.Decode(b)
		if err != nil || img.At(0, 0) != tc.pixel {
			t.Errorf("%#x: %v %v", tc.id, img, err)
		}
	}
}

func TestNintendoConfigHeaders(t *testing.T) {
	for _, tc := range []struct {
		key    string
		read   func(io.Reader) (image.Config, error)
		header []byte
		w, h   int
	}{
		{"gtx", gtx.DecodeConfig, testfixture.GTX()[:220], 8, 8},
		{"xtx", xtx.DecodeConfig, testfixture.XTX()[:172], 17, 9},
		{"txtr", txtr.DecodeConfig, testfixture.TXTR()[:20], 8, 8},
		{"bflim", bflim.DecodeConfig, testfixture.BFLIM(), 32, 16},
	} {
		for _, r := range []io.Reader{bytes.NewReader(tc.header), bytes.NewBuffer(tc.header)} {
			cfg, err := tc.read(r)
			if err != nil || cfg.Width != tc.w || cfg.Height != tc.h || cfg.ColorModel != color.NRGBAModel {
				t.Errorf("%s config %v %v", tc.key, cfg, err)
			}
		}
	}
}

func TestXTXMultipleTextures(t *testing.T) {
	b := testfixture.XTX()
	second := testfixture.XTX()
	second[80] = 0x4f
	copy(second[512:], []byte{0x83, 0xd0, 0x00, 0xf8, 0xe5, 0xeb, 0x7f, 0xc8, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe})
	b = append(b, second[16:]...)
	img, err := xtx.DecodeTexture(bytes.NewReader(b), 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	checkBC6HReferenceSamples(t, img)
	m, err := decoded.FromImage(img)
	if err != nil || m.Texture.TextureCount != 2 || m.Texture.GPUCompression != "BC6H" {
		t.Fatal(m, err)
	}
	for _, pair := range [][2]int{{-1, 0}, {2, 0}, {0, -1}, {1, 2}} {
		if _, err := xtx.DecodeTexture(bytes.NewReader(b), pair[0], pair[1]); err == nil {
			t.Fatal(pair)
		}
	}
}

func TestTXTRDirectAndCompressed(t *testing.T) {
	for _, tc := range []struct {
		id    byte
		size  int
		first color.NRGBA
	}{
		{0, 32, color.NRGBA{255, 255, 255, 255}},
		{3, 32, color.NRGBA{0, 0, 0, 248}},
		{7, 32, color.NRGBA{255, 0, 0, 255}},
		{9, 64, color.NRGBA{0, 17, 34, 248}},
		{10, 32, color.NRGBA{255, 0, 0, 255}},
	} {
		b := make([]byte, 12+tc.size)
		copy(b, []byte{0, 0, 0, tc.id, 0, 4, 0, 4, 0, 0, 0, 1, 248, 0})
		if tc.id == 9 {
			copy(b[44:], []byte{17, 34})
		}
		img, err := picsetgo.Decode(b)
		if err != nil || img.Format != "txtr" || img.At(0, 0) != tc.first {
			t.Errorf("format %d: %v, %v", tc.id, img, err)
		}
	}
}
