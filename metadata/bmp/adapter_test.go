package bmp_test

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/bmp"
)

var le = binary.LittleEndian

func header(size, depth int) []byte {
	b := make([]byte, 14+size)
	copy(b, "BM")
	le.PutUint32(b[10:], uint32(len(b)))
	d := b[14:]
	le.PutUint32(d, uint32(size))
	le.PutUint32(d[4:], 2)
	le.PutUint32(d[8:], 1)
	le.PutUint16(d[12:], 1)
	le.PutUint16(d[14:], uint16(depth))
	le.PutUint32(d[24:], 10000)
	le.PutUint32(d[28:], 5000)
	return b
}

func TestHeaderOnly(t *testing.T) {
	b := header(52, 16)
	d := b[14:]
	le.PutUint32(d[8:], 0xffffffff)
	le.PutUint32(d[16:], 3)
	for i, n := range []uint32{0xf800, 0x07e0, 0x1f} {
		le.PutUint32(d[40+i*4:], n)
	}
	m, err := (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 2 || m.Height != 1 || !slices.Equal(m.Technical.BitsPerChannel, []int{5, 6, 5}) || m.Technical.DPI == nil || *m.Technical.DPI != (metadata.Resolution{X: 254, Y: 127}) || len(m.SourcesFor(metadata.PixelsPerMeter)) != 1 {
		t.Fatal(m, m.Technical)
	}
}

func TestV4Color(t *testing.T) {
	b := header(108, 32)
	for i := range 3 {
		le.PutUint32(b[14+60+16*i:], 1<<30)
		le.PutUint32(b[14+96+4*i:], 1<<16)
	}
	m, err := (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Color == nil || m.Color.TransferFunction != "Linear" || m.Color.Chromaticities.Red.X != 1 || m.Color.WhitePoint.X != 1.0/3 || *m.Technical.HasAlpha || m.Technical.BitsPerPixel != 32 {
		t.Fatal(m, err)
	}
	le.PutUint32(b[14+56:], 0x73524742)
	m, err = (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Color == nil || m.Color.TransferFunction != "sRGB" || m.Color.Gamma != nil {
		t.Fatal(m, err)
	}
}

func TestV5ProfileRanges(t *testing.T) {
	b := append(header(124, 24), make([]byte, 8)...)
	le.PutUint32(b[14+56:], 0x4d424544)
	le.PutUint32(b[14+112:], 132)
	le.PutUint32(b[14+116:], 132)
	profile := make([]byte, 132)
	binary.BigEndian.PutUint32(profile, 132)
	profile[8] = 4
	copy(profile[12:], "mntrRGB XYZ ")
	copy(profile[36:], "acsp")
	b = append(b, profile...)
	m, err := (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Color == nil || m.Color.ICCColorSpace != "RGB" || !bytes.Equal(m.Color.ICCProfile, profile) || len(m.Warnings) != 0 {
		t.Fatal(m, err)
	}
	for _, off := range []uint32{0, 124, 131, 133, 0xffffffff} {
		le.PutUint32(b[14+112:], off)
		if _, err := (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b)); err == nil {
			t.Fatal("accepted", off)
		}
	}
	le.PutUint32(b[14+112:], 132)
	le.PutUint32(b[14+56:], 0x4c494e4b)
	m, err = (bmp.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Color != nil || m.Native[2].Name != "LinkedProfile" {
		t.Fatal(m, err)
	}
}
