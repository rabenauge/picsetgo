package all_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"fmt"
	"image/color"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestXISFCompression(t *testing.T) {
	for _, codec := range []string{"zlib", "zstd", "lz4", "lz4hc"} {
		// Two byte lanes for 128 little-endian 16-bit samples.
		raw := append(bytes.Repeat([]byte{0x12}, 128), bytes.Repeat([]byte{0xab}, 128)...)
		var buf bytes.Buffer
		switch codec {
		case "zlib":
			z := zlib.NewWriter(&buf)
			z.Write(raw)
			z.Close()
		case "zstd":
			z, _ := zstd.NewWriter(&buf)
			z.Write(raw)
			z.Close()
		default:
			dst := make([]byte, lz4.CompressBlockBound(len(raw)))
			n, err := lz4.CompressBlock(raw, dst, nil)
			if err != nil || n == 0 {
				t.Fatal(err)
			}
			buf.Write(dst[:n])
		}
		b := testfixture.XISFHeader(fmt.Sprintf(`<xisf version="1.0"><Image geometry="128:1:1" sampleFormat="UInt16" colorSpace="Gray" location="embedded" compression="%s+sh:256:2"><Data encoding="base64">%s</Data></Image></xisf>`, codec, base64.StdEncoding.EncodeToString(buf.Bytes())))
		im, err := picsetgo.DecodeBySignature(b)
		if err != nil || im == nil || im.Format != "xisf" || im.At(127, 0) != (color.Gray16{Y: 0xab12}) {
			t.Errorf("%s %v", codec, err)
		}
	}
}
func TestXISFInterleaved(t *testing.T) {
	b := testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="2:1:4" sampleFormat="Float32" bounds="0:1" byteOrder="big" pixelStorage="Normal" colorSpace="RGB" location="inline:hex">3f8000003f000000000000003f000000000000003f800000000000003f800000</Image></xisf>`)
	im, err := picsetgo.DecodeBySignature(b)
	if err != nil || im == nil || im.At(0, 0) != (color.NRGBA64{R: 65535, G: 32768, A: 32768}) {
		t.Fatal(im, err)
	}
}

func TestXISFGrayAlphaToFloatFITS(t *testing.T) {
	data := testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:2" sampleFormat="Float32" location="inline:hex">000020400000003f</Image></xisf>`)
	im, err := picsetgo.DecodeBySignature(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := picsetgo.EncodeBytes(im, "fits", nil)
	if err != nil || !bytes.Contains(b[:2880], []byte("BITPIX  =                  -32")) || !bytes.Equal(b[2880:2884], []byte{0x40, 0x20, 0, 0}) || bytes.Contains(b[:2880], []byte("NAXIS3")) {
		t.Fatal("lost native sample", err)
	}
}

func TestXISFUInt64ToFITS(t *testing.T) {
	b := testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="1:1:1" sampleFormat="UInt64" location="inline:hex">0100000000000080</Image></xisf>`)
	im, err := picsetgo.DecodeBySignature(b)
	if err != nil {
		t.Fatal(err)
	}
	out, err := picsetgo.EncodeBytes(im, "fits", nil)
	if err != nil || !bytes.Equal(out[2880:2888], []byte{0, 0, 0, 0, 0, 0, 0, 1}) {
		t.Fatal("loss of precision", err)
	}
}

func TestXISFSubblocks(t *testing.T) {
	b := testfixture.XISFHeader(`<xisf version="1.0"><Image geometry="2:1:1" sampleFormat="UInt16" byteOrder="big" location="inline:hex" compression="lz4+sh:4:2" subblocks="2,2:2,2">11223344</Image></xisf>`)
	im, err := picsetgo.DecodeBySignature(b)
	if err != nil || im.At(0, 0) != (color.Gray16{Y: 0x1133}) || im.At(1, 0) != (color.Gray16{Y: 0x2244}) {
		t.Fatal(im, err)
	}
}
