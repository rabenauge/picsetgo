package fits

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func primary(bitpix int, pix []byte, extra ...string) []byte {
	cards := []string{"SIMPLE  =                    T", fmt.Sprintf("BITPIX  = %d", bitpix), "NAXIS   = 2", "NAXIS1  = 2", "NAXIS2  = 1"}
	return testfixture.FITSHDU(pix, append(cards, extra...)...)
}

func TestFITSImages(t *testing.T) {
	b := testfixture.FITS()
	cfg, err := DecodeConfig(bytes.NewReader(b[:4*2880]))
	if err != nil || cfg.Width != 2 || cfg.Height != 2 {
		t.Fatal(cfg, err)
	}
	img, err := Decode(bytes.NewBuffer(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.At(0, 0) != (color.Gray16{Y: 32768}) || img.At(1, 0) != (color.Gray16{Y: 65535}) || img.At(0, 1) != (color.Gray16{}) {
		t.Fatal("unsigned 16-bit layout", img.At(0, 0))
	}
	entries, err := (Decoder{}).CollectionEntries(b)
	if err != nil || len(entries) != 2 || entries[0].Info.SourceIndex != 2 || entries[1].Info.Name != "RGB" {
		t.Fatal(entries, err)
	}
	rgb, err := entries[1].Decode(picsetgo.DecodeLimits{})
	if err != nil || rgb.At(0, 0) != (color.NRGBA64{R: 514, G: 1028, B: 1542, A: 65535}) {
		t.Fatal(rgb, err)
	}
	if _, err := entries[0].Decode(picsetgo.DecodeLimits{MaxPixels: 3}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}

func TestSampleTypes(t *testing.T) {
	for _, tt := range []struct {
		bits int
		raw  []byte
		want float64
	}{
		{8, []byte{7, 9}, 7}, {16, []byte{255, 254, 0, 2}, -2}, {32, []byte{255, 255, 255, 253, 0, 0, 0, 1}, -3},
		{64, binary.BigEndian.AppendUint64(make([]byte, 0, 16), uint64(1)<<62), 1 << 62},
		{-32, binary.BigEndian.AppendUint32(nil, math.Float32bits(-1.25)), -1.25}, {-64, binary.BigEndian.AppendUint64(nil, math.Float64bits(9.25)), 9.25},
	} {
		b := primary(tt.bits, tt.raw, "BSCALE  = 2.0D+00", "BZERO   = 1")
		im, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(tt.bits, err)
		}
		v, ok := im.(*picsetgo.Image).Image.(*Image).PhysicalAt(0, 0, 0)
		if !ok || v != 2*tt.want+1 {
			t.Fatal(tt.bits, v)
		}
	}
}

func TestInvalidSamples(t *testing.T) {
	for _, b := range [][]byte{primary(16, []byte{0, 7, 0, 0}, "BLANK   = 7"), primary(-32, []byte{0x7f, 0xc0, 0, 0, 0, 0, 0, 0})} {
		im, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := im.(*picsetgo.Image).Image.(*Image).PhysicalAt(0, 0, 0); ok {
			t.Fatal("missing sample accepted")
		}
	}
}

func TestCubePlanes(t *testing.T) {
	b := testfixture.FITSHDU([]byte{9, 14, 33}, "SIMPLE  = T", "BITPIX  = 8", "NAXIS   = 3", "NAXIS1  = 1", "NAXIS2  = 1", "NAXIS3  = 3", "CTYPE3  = 'FREQ'")
	e, err := (Decoder{}).CollectionEntries(b)
	if err != nil || len(e) != 3 || e[2].Info.Layer != 2 {
		t.Fatal(e, err)
	}
	im, err := e[2].Decode(picsetgo.DecodeLimits{})
	if err != nil || im.At(0, 0) != (color.Gray16{Y: 33 * 257}) {
		t.Fatal(im, err)
	}
}

func TestRejectMalformed(t *testing.T) {
	good := primary(16, []byte{0, 1, 0, 2})
	for _, b := range [][]byte{good[:2879], good[:2883], primary(24, nil), primary(8, nil, "BSCALE  = NaN"), primary(8, nil, "NAXIS1  = 0"), testfixture.FITSHDU(nil, "SIMPLE  = T", "BITPIX  = 64", "NAXIS   = 2", "NAXIS1  = 2147483647", "NAXIS2  = 2147483647"), testfixture.FITSHDU(nil, "SIMPLE  = F", "BITPIX  = 8", "NAXIS   = 0")} {
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Fatal("accepted malformed input")
		}
	}
}

func TestIndependentHeaders(t *testing.T) {
	entries, err := (Decoder{}).CollectionEntries(primary(8, []byte{5, 6}, "BLANK   = 5"))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		im, err := entries[0].Decode(picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatal(err)
		}
		h := im.Meta["fits"].(Header)
		if h.Axes[0] != 2 || h.Keywords["BLANK"][0] != "5" {
			t.Fatal(h)
		}
		h.Axes[0], h.Keywords["BLANK"][0], *h.Blank = 3, "6", 6
		if _, ok := im.Image.(*Image).PhysicalAt(0, 0, 0); ok {
			t.Fatal("header mutation changed samples")
		}
	}
}

func TestExactIntegerSamples(t *testing.T) {
	// The two values round to the same float64. BLANK applies before conversion.
	raw := binary.BigEndian.AppendUint64(nil, 1<<62)
	raw = binary.BigEndian.AppendUint64(raw, 1<<62+1)
	im, err := DecodeHDU(bytes.NewReader(primary(64, raw, "BLANK   = 4611686018427387904")), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	samples := im.Image.(*Image)
	_, first := samples.PhysicalAt(0, 0, 0)
	_, second := samples.PhysicalAt(1, 0, 0)
	if first || !second || !bytes.Equal(samples.Pix, raw) {
		t.Fatalf("invalid integer samples %x", samples.Pix)
	}
}
