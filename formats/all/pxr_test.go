package all_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/pxr"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestPXRImport(t *testing.T) {
	b := testfixture.PXR()
	info, err := picsetgo.Identify(b[:512])
	if err != nil || info.Format != "pxr" || info.Width != 2 || info.Height != 2 {
		t.Fatal(info, err)
	}
	img, err := picsetgo.DecodeBySignature(b)
	if err != nil || img == nil || img.Format != "pxr" {
		t.Fatal(img, err)
	}
	if img.At(0, 0) != (color.NRGBA{255, 0, 0, 255}) || img.At(1, 1) != (color.NRGBA{13, 24, 35, 255}) {
		t.Fatal("channel order or orientation")
	}
	clear(b[1024:])
	if img.At(1, 1) != (color.NRGBA{13, 24, 35, 255}) {
		t.Fatal("aliases input")
	}
	reg, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	key, err := all.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
	if err != nil || key != "pxr" {
		t.Fatal(key, err)
	}
	m, err := reg.Read(t.Context(), key, bytes.NewReader(b[:512]))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Native) != 1 || !bytes.Equal(m.Native[0].Data, b[:512]) {
		t.Fatal("missing header")
	}
	dm, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []*metadata.Metadata{m, dm} {
		if v.Fields[metadata.Description][0] != "Studio test" || v.Technical.ChannelCount != 3 || v.Technical.BitDepth != 8 {
			t.Fatal(v)
		}
	}
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxPixels: 3}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
}

func pxrTile(w, h, mask, storage, alpha uint16, pix ...byte) []byte {
	b := testfixture.PXR()[:1024]
	for i, v := range []uint16{h, w, h, w, mask, storage, 1024, alpha} {
		binary.LittleEndian.PutUint16(b[416+2*i:], v)
	}
	binary.LittleEndian.PutUint32(b[516:], uint32(len(pix)))
	return append(b, pix...)
}

func TestPXRFormats(t *testing.T) {
	for _, tc := range []struct {
		name string
		b    []byte
		want color.Color
	}{
		{"mono", pxrTile(1, 1, 8, 2, 0, 0xa1), color.Gray{Y: 161}},
		{"straight", pxrTile(1, 1, 15, 2, 1, 200, 100, 10, 128), color.NRGBA{200, 100, 10, 128}},
		{"matted", pxrTile(1, 1, 15, 2, 0, 100, 50, 5, 128), color.RGBA{100, 50, 5, 128}},
		{"fixed-point", pxrTile(1, 1, 14, 3, 0, 0, 4, 0, 8, 0, 12), color.NRGBA64{32768, 65535, 0, 65535}},
		{"wide run", pxrTile(2, 1, 8, 1, 0, 0, 0x20, 1, 0, 4), color.Gray16{Y: 32768}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := picsetgo.DecodeBySignature(tc.b)
			if err != nil || img == nil {
				t.Fatal(err)
			}
			if got := img.At(img.Bounds().Dx()-1, 0); got != tc.want {
				t.Fatal(got)
			}
		})
	}
}

func TestPXRPackets(t *testing.T) {
	b := pxrTile(4, 2, 15, 0, 1,
		0, 0x10, 1, 2, 3, 4, 0, 0x20, 2, 5, 6, 7, 8,
		0, 0, 0,
		0, 0x30, 9, 10, 11, 12, 0, 0x40, 13, 2, 14, 15, 16)
	binary.LittleEndian.PutUint16(b[428:], 16)
	im, err := picsetgo.DecodeBySignature(b)
	if err != nil || im == nil {
		t.Fatal(err)
	}
	for i, want := range []color.NRGBA{{1, 2, 3, 4}, {5, 6, 7, 8}, {10, 11, 12, 9}, {14, 15, 16, 13}} {
		if got := im.At(3*(i%2), i/2); got != want {
			t.Fatal(i, got)
		}
	}
}

func TestPXRTiles(t *testing.T) {
	b := pxrTile(3, 1, 8, 2, 0, 12, 13, 10, 11)
	binary.LittleEndian.PutUint16(b[422:], 2)
	for i, v := range []uint32{1026, 2, 1024, 2} {
		binary.LittleEndian.PutUint32(b[512+4*i:], v)
	}
	im, err := picsetgo.DecodeBySignature(b)
	if err != nil || im == nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if im.At(i, 0) != (color.Gray{Y: byte(10 + i)}) {
			t.Fatal(i, im.At(i, 0))
		}
	}
	clear(b[520:528])
	im, err = picsetgo.DecodeBySignature(b)
	if err != nil || im.At(2, 0) != (color.Gray{}) {
		t.Fatal(im, err)
	}
}

func TestPXRMalformed(t *testing.T) {
	b := testfixture.PXR()
	for _, data := range [][]byte{b[:511], b[:516], b[:len(b)-1], pxrTile(1, 1, 0, 2, 1, 10), pxrTile(1, 1, 14, 4, 1, 10), pxrTile(1, 1, 8, 0, 0, 0, 0x20, 1, 7), pxrTile(1, 1, 14, 0, 0, 0, 0x30, 0, 0, 0, 0), pxrTile(65535, 65535, 15, 2, 1, 0)} {
		if im, err := picsetgo.DecodeBySignature(data); err == nil || im != nil {
			t.Fatal("accepted invalid raster")
		}
	}
	for _, v := range []uint32{1, 515, 0xffffffff} {
		binary.LittleEndian.PutUint32(b[512:], v)
		if _, err := picsetgo.DecodeBySignature(b); err == nil {
			t.Fatal("invalid offset", v)
		}
	}
}

func TestPXRFlatAndTwelveBitSamples(t *testing.T) {
	b := pxrTile(3, 1, 8, 3, 0, 0xff, 15, 0, 8, 1, 0)
	clear(b[420:424])
	clear(b[512:520])
	img, err := picsetgo.DecodeBySignature(b)
	if err != nil || img == nil {
		t.Fatal(err)
	}
	raw, ok := img.Image.(*pxr.Image12)
	if !ok || raw.Pix[0] != 4095 || raw.Pix[1] != 2048 || raw.Pix[2] != 1 {
		t.Fatal("fixed point codes")
	}
	if img.At(0, 0) != (color.Gray16{}) || img.At(1, 0) != (color.Gray16{Y: 65535}) {
		t.Fatal("display range")
	}
	if _, err := picsetgo.DecodeBySignature(b[:len(b)-1]); err == nil {
		t.Fatal("accepted truncated data")
	}
}

func TestPXRRepeatedEncodedRanges(t *testing.T) {
	// Reused directory entries must not let a small input trigger an
	// unbounded number of scans through the same padding blocks.
	b := pxrTile(10000, 1, 8, 0, 0)
	b = append(b, make([]byte, 200000)...)
	binary.LittleEndian.PutUint16(b[422:], 1)
	binary.LittleEndian.PutUint16(b[428:], 4)
	for i := range 10000 {
		binary.LittleEndian.PutUint32(b[512+i*8:], 81920)
		binary.LittleEndian.PutUint32(b[516+i*8:], 65536)
	}
	copy(b[81920:], []byte{0, 0x10, 0x7f})
	if _, err := picsetgo.DecodeBySignature(b); err == nil {
		t.Fatal("excessive aggregate tile lengths accepted")
	}
}
