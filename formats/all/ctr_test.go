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
	"github.com/rabenauge/picsetgo/formats/bclim"
	"github.com/rabenauge/picsetgo/formats/ctpk"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	meta "github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestCTRImport(t *testing.T) {
	r, err := meta.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, pixel string
		b          []byte
		size       image.Point
		first      color.NRGBA
	}{
		{"bclim", "RGBA8", testfixture.BCLIM(), image.Pt(9, 3), color.NRGBA{17, 34, 51, 128}},
		{"ctpk", "RGB565", testfixture.CTPK(), image.Pt(8, 8), color.NRGBA{255, 0, 0, 255}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			orig := bytes.Clone(tc.b)
			info, err := picsetgo.Identify(tc.b)
			if err != nil || info.Format != tc.key || image.Pt(info.Width, info.Height) != tc.size {
				t.Fatal(info, err)
			}
			got, err := picsetgo.DecodeBySignature(tc.b)
			if err != nil || got == nil || got.At(0, 0) != tc.first || got.Bounds().Size() != tc.size {
				t.Fatal(got, err)
			}
			key, err := meta.Detect(t.Context(), bytes.NewReader(tc.b), int64(len(tc.b)))
			if err != nil || key != tc.key {
				t.Fatal(key, err)
			}
			for _, src := range []io.Reader{bytes.NewReader(tc.b), bytes.NewBuffer(tc.b)} {
				m, err := r.Read(t.Context(), key, src)
				if err != nil || m.Texture == nil || m.Texture.Platform != "Nintendo 3DS" || m.Texture.TextureFormat != tc.pixel || m.Technical.MIMEType != info.MimeType {
					t.Fatal(m, err)
				}
			}
			for _, src := range []io.Reader{bytes.NewReader(tc.b), bytes.NewBuffer(tc.b)} {
				img, err := picsetgo.DecodeReader(src)
				if err != nil || !reflect.DeepEqual(got, img) {
					t.Fatal(img, err)
				}
			}
			if _, err := picsetgo.DecodeWithLimits(tc.b, picsetgo.DecodeLimits{MaxDecodedBytes: tc.size.X*tc.size.Y*4 - 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatal(err)
			}
			if !bytes.Equal(orig, tc.b) {
				t.Fatal("modified source")
			}
		})
	}
}

func TestBCLIMTiles(t *testing.T) {
	b := testfixture.BCLIM()
	img, err := bclim.Decode(bytes.NewReader(b))
	if err != nil || img.At(2, 1) != (color.NRGBA{0, 255, 0, 255}) || img.At(8, 2) != (color.NRGBA{0, 0, 255, 0}) {
		t.Fatal(img, err)
	}
	cfg, err := bclim.DecodeConfig(bytes.NewBuffer(b))
	if err != nil || cfg.Width != 9 || cfg.Height != 3 {
		t.Fatal(cfg, err)
	}
	for _, off := range []int{5, 6, 12, 16, 24, 28, 30, 32, 33, 36} {
		b := testfixture.BCLIM()
		b[len(b)-40+off] = 255
		if _, err := picsetgo.Decode(b); err == nil {
			t.Errorf("accepted invalid footer field at %d", off)
		}
	}
}

func TestCTPKSelection(t *testing.T) {
	b := testfixture.CTPK()
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	entries := c.Entries()
	if len(entries) != 3 || entries[1].Name != "mask.tga" || entries[2].SourceIndex != 1 || entries[2].Kind != picsetgo.EntryMipLevel || entries[2].Level != 1 || entries[2].Width != 8 || entries[2].Height != 4 {
		t.Fatal(entries)
	}
	img, err := c.Decode(2)
	if err != nil || img.At(1, 0) != (color.NRGBA{98, 234, 183, 68}) || img.At(0, 1) != (color.NRGBA{0, 4, 0, 17}) || img.At(3, 3) != (color.NRGBA{100, 83, 253, 255}) {
		t.Fatal(img, err)
	}
	m, err := c.Metadata(2)
	if err != nil || m.Width != 16 || m.Texture.Name != "mask.tga" || m.Texture.TextureCount != 2 || m.Texture.MipmapCount != 2 || m.Texture.NativeFlags["timestamp"] != 1235 || m.Texture.GPUCompression != "ETC1A4" || m.Texture.BytesPerBlock != 16 {
		t.Fatal(m, err)
	}
	snapshot, err := decoded.FromImage(img)
	if err != nil || !reflect.DeepEqual(snapshot.Texture, m.Texture) {
		t.Fatal(snapshot.Texture, m.Texture, err)
	}
	selected, err := ctpk.DecodeTexture(bytes.NewReader(b), 1, 1)
	if err != nil || !reflect.DeepEqual(img, selected) {
		t.Fatal(selected, err)
	}
	for _, pair := range [][2]int{{-1, 0}, {2, 0}, {0, 1}, {1, -1}, {1, 2}} {
		if _, err := ctpk.DecodeTexture(bytes.NewReader(b), pair[0], pair[1]); err == nil {
			t.Fatal(pair)
		}
	}
	if _, err := c.DecodeWithLimits(2, picsetgo.DecodeLimits{MaxPixels: 31}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}

func TestCTPKBounds(t *testing.T) {
	for _, off := range []int{6, 8, 12, 32, 36, 40, 44, 48, 52} {
		b := testfixture.CTPK()
		binary.LittleEndian.PutUint32(b[off:], 0xffffffff)
		if _, err := picsetgo.Decode(b); err == nil {
			t.Errorf("accepted invalid field at %d", off)
		}
	}
	b := testfixture.CTPK()
	for i := 4; i < len(b); i++ {
		if _, err := picsetgo.Decode(b[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
}

func TestBCLIMFooter(t *testing.T) {
	b := testfixture.BCLIM()
	// The first texel can look like a PlayStation TIM signature.
	binary.LittleEndian.PutUint32(b, 16)
	key, err := meta.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
	if err != nil || key != "bclim" {
		t.Errorf("detected %q, %v", key, err)
	}
	// Split the footer across two reads on a forward-only stream.
	b = append(make([]byte, (32<<10)-len(b)+8), b...)
	binary.LittleEndian.PutUint32(b[len(b)-28:], uint32(len(b)))
	cfg, err := bclim.DecodeConfig(bytes.NewBuffer(b))
	if err != nil || cfg.Width != 9 || cfg.Height != 3 {
		t.Fatal(cfg, err)
	}
}

func TestCTPKMipPadding(t *testing.T) {
	b := testfixture.CTPK()
	// An extra 32 bytes between levels belongs to the first level's size.
	b = append(b, make([]byte, 32)...)
	copy(b[544:], b[512:576])
	clear(b[512:544])
	o := binary.LittleEndian
	o.PutUint32(b[12:], 352)
	o.PutUint32(b[68:], 224)
	o.PutUint32(b[100:], 160)
	img, err := ctpk.DecodeTexture(bytes.NewReader(b), 1, 1)
	if err != nil || img.At(1, 0) != (color.NRGBA{98, 234, 183, 68}) {
		t.Fatal(img, err)
	}
}
