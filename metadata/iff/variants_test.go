package iff_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
)

func TestRGFXAndIMAG(t *testing.T) {
	be := binary.BigEndian
	rghd := make([]byte, 52)
	for off, word := range map[int]uint32{8: 640, 12: 480, 16: 700, 20: 540, 24: 24, 28: 24, 32: 1920, 36: 1, 40: 1, 44: 1, 48: 2} {
		be.PutUint32(rghd[off:], word)
	}
	rgfx := form("RGFX", chunk("RGHD", rghd, 0), chunk("NAME", []byte("Scene"), 0xaa), chunk("RBOD", []byte{123}, 0x77))
	ihdr := []byte{1, 144, 1, 144, 0, 240, 0, 4, 0, 8, 0, 0, 0, 0}
	imag := form("IMAG", chunk("IHDR", ihdr, 0), chunk("PLTE", []byte{0, 3, 0, 1, 255, 1, 2}, 0xee), chunk("IDAT", []byte{43}, 0x52))
	a := iff.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(rgfx))
	if err != nil || m.Variant != "RGFX" || m.Width != 640 || m.Height != 480 || m.Technical.Compression != "XPK" || m.Technical.BitsPerPixel != 24 || m.Fields[metadata.Title][0] != "Scene" || m.Retro.PageWidth != 700 || len(m.Native) != 2 {
		t.Fatalf("RGFX %+v, %v", m, err)
	}
	m, err = a.Read(t.Context(), bytes.NewReader(imag))
	if err != nil || m.Variant != "IMAG" || m.Width != 400 || m.Height != 240 || m.Technical.ColorModel != "CLUT8" || m.Retro.ColorRegisters[0].Index != 3 || m.Retro.Palette[0] != "#ff0102ff" || len(m.Native) != 2 {
		t.Fatalf("IMAG %+v, %v", m, err)
	}
	be.PutUint32(rghd[48:], 1)
	rc := make([]byte, 776)
	rc[3], rc[7], rc[8] = 1, 7, 0xff
	indexed := form("RGFX", chunk("RGHD", rghd, 0), chunk("RCOL", rc, 0))
	m, err = a.Read(t.Context(), bytes.NewReader(indexed))
	if err != nil || len(m.Retro.Palette) != 256 || m.Retro.Palette[0] != "#ff0000ff" || *m.Retro.TransparentIndex != 7 {
		t.Fatalf("RGFX palette: %+v %v", m, err)
	}
	for _, src := range [][]byte{rgfx, imag} {
		if err := a.Rewrite(t.Context(), bytes.NewReader(src), io.Discard, nil); !errors.Is(err, metadata.ErrUnsupported) {
			t.Fatalf("unexpected rewrite %v", err)
		}
		if err := a.Sanitize(t.Context(), bytes.NewReader(src), io.Discard, metadata.StripMetadata); !errors.Is(err, metadata.ErrUnsupported) {
			t.Fatalf("unexpected sanitize %v", err)
		}
	}
	for _, bad := range [][]byte{
		form("IMAG", chunk("IHDR", ihdr[:10], 0)), form("RGFX", chunk("RGHD", rghd[:48], 0)),
		form("IMAG", chunk("IHDR", ihdr, 0), chunk("PLTE", []byte{0, 0, 0, 1, 1}, 0)),
		form("RGFX", chunk("RGHD", rghd, 0), chunk("RGHD", rghd, 0)),
	} {
		if _, err := a.Read(t.Context(), bytes.NewReader(bad)); err == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}

func TestMayaIFF(t *testing.T) {
	h := make([]byte, 32)
	be := binary.BigEndian
	be.PutUint32(h, 320)
	be.PutUint32(h[4:], 200)
	be.PutUint32(h[12:], 3)
	be.PutUint16(h[16:], 1)
	be.PutUint16(h[18:], 1)
	be.PutUint32(h[20:], 1)
	data := append([]byte("CIMG"), chunk("TBHD", h, 0)...)
	data = append(data, chunk("HIST", []byte("x"), 0)...)
	data = append(data, 0xef, 0xff)
	data = append(data, chunk("FOR4", []byte("TBMP"), 0)...)
	b := chunk("FOR4", data, 0)
	a := iff.MayaAdapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Format != "mayaiff" || m.Variant != "CIMG" || m.Width != 320 || m.Height != 200 || m.Technical.BitsPerPixel != 64 || m.Technical.Compression != "RLE" || len(m.Native) != 2 || string(m.Native[1].Data) != "x" {
		t.Fatalf("Maya %+v, %v", m, err)
	}
	if _, err := a.Read(t.Context(), bytes.NewBuffer(b)); err != nil {
		t.Fatalf("forward-only: %v", err)
	}
	for _, bad := range [][]byte{b[:len(b)-1], append(bytes.Clone(b), 1), chunk("FOR4", []byte("CIMG"), 0), form("ILBM", bitmapHeader())} {
		if _, err := a.Read(t.Context(), bytes.NewReader(bad)); err == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}
