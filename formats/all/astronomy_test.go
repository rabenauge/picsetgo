package all_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/ser"
	"github.com/rabenauge/picsetgo/formats/xisf"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestAstronomyCollections(t *testing.T) {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write(testfixture.FITS())
	z.Close()
	for _, tc := range []struct {
		name  string
		b     []byte
		want  color.NRGBA64
		field metadata.Field
		value string
	}{
		{"fits", buf.Bytes(), color.NRGBA64{514, 1028, 1542, 65535}, "", ""},
		{"xisf", testfixture.XISF(), color.NRGBA64{257, 771, 1285, 65535}, metadata.Title, "M42"},
		{"ser", testfixture.SER(), color.NRGBA64{6, 5, 4, 65535}, metadata.Authors, "Ana"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			key, err := all.Detect(t.Context(), bytes.NewReader(tc.b), int64(len(tc.b)))
			if err != nil || key != tc.name {
				t.Fatal(key, err)
			}
			c, err := picsetgo.OpenCollectionBytes(tc.b)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if c.Len() != 2 {
				t.Fatal(c.Len())
			}
			im, err := c.Decode(1)
			if err != nil || color.NRGBA64Model.Convert(im.At(0, 0)) != tc.want {
				t.Fatal(im, err)
			}
			m, err := c.Metadata(1)
			if err != nil || m.Format != tc.name || m.Technical == nil {
				t.Fatal(m, err)
			}
			if tc.field != "" && (len(m.Fields[tc.field]) == 0 || m.Fields[tc.field][0] != tc.value) {
				t.Fatal(m.Fields)
			}
			if tc.name == "ser" && c.Entries()[0].Ticks != 400000 {
				t.Fatal(c.Entries())
			}
			if tc.name == "xisf" {
				im, err = c.Decode(0)
				if err != nil || im.At(0, 0) != (color.Gray16{Y: 0x1234}) {
					t.Fatal(im, err)
				}
			}
			if _, err := picsetgo.DecodeBySignature(tc.b[:len(tc.b)/2]); err == nil && tc.name != "xisf" {
				t.Fatal("truncated")
			}
		})
	}
}

func TestSERPixelLayouts(t *testing.T) {
	for _, tc := range []struct {
		id, depth, order byte
		pixels           []byte
		want             color.Color
	}{
		{0, 8, 0, []byte{123}, color.Gray16{Y: 123 * 257}},
		{8, 16, 1, []byte{0x12, 0x34}, color.Gray16{Y: 0x1234}},
		{100, 8, 0, []byte{1, 2, 3}, color.NRGBA64{R: 257, G: 514, B: 771, A: 65535}},
	} {
		b := testfixture.SER()[:178]
		b[18], b[22], b[34], b[38] = tc.id, tc.order, tc.depth, 1
		im, err := picsetgo.DecodeBySignature(append(b, tc.pixels...))
		if err != nil || im.At(0, 0) != tc.want {
			t.Fatal(tc, err)
		}
	}
}

func TestSERDepth(t *testing.T) {
	b := testfixture.SER()[:178]
	b[18], b[34], b[38] = 0, 12, 1
	im, err := picsetgo.DecodeBySignature(append(b, 0xff, 0x0f))
	if err != nil || im == nil || im.At(0, 0) != (color.Gray16{Y: 65535}) {
		t.Fatal(im, err)
	}
}

func TestAstronomyValidation(t *testing.T) {
	for _, b := range [][]byte{testfixture.SER()[:200], testfixture.SER()[:185],
		testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:1" sampleFormat="UInt8" location="attachment:20:1"/></xisf>`),
		testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:1" sampleFormat="UInt8" location="url:https://example.invalid/"/></xisf>`),
		testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:1" sampleFormat="UInt8" location="inline:hex" checksum="sha256:0000">ab</Image></xisf>`),
		testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="100000:100000:3" sampleFormat="Float64" location="inline:hex">ff</Image></xisf>`),
		testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:1" sampleFormat="UInt8" location="inline:hex" compression="zlib:536870912">ff</Image></xisf>`),
	} {
		if _, err := picsetgo.DecodeBySignature(b); err == nil {
			t.Errorf("accepted malformed %.8s", b)
		}
	}
	for _, b := range [][]byte{testfixture.XISF(), testfixture.SER()} {
		c, err := picsetgo.OpenCollectionBytes(b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.DecodeWithLimits(1, picsetgo.DecodeLimits{MaxDecodedBytes: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatal(err)
		}
		c.Close()
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	z.Write([]byte("An unrelated file"))
	z.Close()
	if im, err := picsetgo.DecodeBySignature(buf.Bytes()); im != nil || err != nil {
		t.Fatal("unrelated gzip detected")
	}
}

func TestAstronomyMetadata(t *testing.T) {
	c, err := picsetgo.OpenCollectionBytes(testfixture.SER())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := c.Metadata(1)
	if err != nil || s.SER == nil || s.SER.TimestampUTC != "1970-01-01T00:00:00.04Z" || s.SER.Frame != 1 || s.Animation.Duration != 40 || s.Frame == nil {
		t.Fatal(s, err)
	}
	im, err := ser.DecodeFrame(bytes.NewReader(testfixture.SER()), 1)
	if err != nil {
		t.Fatal(err)
	}
	sm, err := decoded.FromImage(im)
	if err != nil || sm.SER == nil || *sm.SER != *s.SER {
		t.Fatal(sm, err)
	}
	x, err := xisf.DecodeImage(bytes.NewReader(testfixture.XISF()), 1)
	if err != nil {
		t.Fatal(err)
	}
	xm, err := decoded.FromImage(x)
	if err != nil || xm.XISF == nil || xm.XISF.Index != 1 || xm.XISF.Properties["Instrument:Camera:Name"] != "Cam" {
		t.Fatal(xm, err)
	}
	xm.XISF.Keywords["OBJECT"][0] = "changed"
	again, err := decoded.FromImage(x)
	if err != nil || again.XISF.Keywords["OBJECT"][0] != "M42" {
		t.Fatal("shared metadata")
	}
}
