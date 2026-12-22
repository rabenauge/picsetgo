package dds

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDDSSelectMipLevel(t *testing.T) {
	var compressed []byte
	for _, endpoints := range []uint16{0xf800, 0xf800, 0x07e0, 0x001f} {
		compressed = append(compressed, buildDXT1Block(endpoints, 0, [16]uint8{})...)
	}
	data := buildDX10DDS(5, 3, 71, 1, compressed)
	binary.LittleEndian.PutUint32(data[28:32], 3)

	for level, want := range []struct {
		bounds image.Point
		color  color.NRGBA
	}{
		{image.Pt(5, 3), color.NRGBA{R: 255, A: 255}},
		{image.Pt(2, 1), color.NRGBA{G: 255, A: 255}},
		{image.Pt(1, 1), color.NRGBA{B: 255, A: 255}},
	} {
		img, err := DecodeMipLevel(bytes.NewReader(data), level)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != want.bounds || img.At(0, 0) != want.color || len(img.Frames) != 0 {
			t.Errorf("level %d got bounds %v, color %v, %d frames", level, img.Bounds(), img.At(0, 0), len(img.Frames))
		}
		if img.Meta["mipmapLevel"] != level || img.Meta["mipmapCount"] != uint32(3) {
			t.Errorf("level %d metadata %v", level, img.Meta)
		}
	}
	for _, level := range []int{-1, 3} {
		if _, err := DecodeMipLevel(bytes.NewReader(data), level); err == nil {
			t.Errorf("accepted mipmap level %d", level)
		}
	}
	if _, err := (Decoder{}).Decode(data[:len(data)-1]); err != nil {
		t.Fatalf("regression in base mipmap of incomplete chain: %v", err)
	}
	if _, err := DecodeMipLevel(bytes.NewReader(data[:len(data)-1]), 2); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("incomplete requested mipmap returned %v", err)
	}
}

func TestDDSUncompressedMipmapUsesBasePitch(t *testing.T) {
	// Top level 3x2 is padded to 16 bytes, level 1 has one tightly packed pixel.
	pixels := make([]byte, 32)
	pixels = append(pixels, 3, 2, 1)
	data := buildDDS(3, 2, 24, 0xff0000, 0xff00, 0xff, 0, pixels)
	binary.LittleEndian.PutUint32(data[8:12], 8)
	binary.LittleEndian.PutUint32(data[20:24], 16)
	binary.LittleEndian.PutUint32(data[28:32], 2)
	img, err := DecodeMipLevel(bytes.NewReader(data), 1)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != image.Pt(1, 1) || img.At(0, 0) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatalf("level 1 returned bounds %v, color %v", img.Bounds(), img.At(0, 0))
	}
}

func TestDDSUncompressedMipmapsWithAlignedRows(t *testing.T) {
	const baseBytes, middleBytes = 24 * 5, 12 * 2
	pixels := make([]byte, baseBytes+middleBytes)
	pixels = append(pixels, 5, 4, 3, 0)
	data := buildDDS(7, 5, 24, 0xff0000, 0xff00, 0xff, 0, pixels)
	binary.LittleEndian.PutUint32(data[8:12], ddsdPitch)
	binary.LittleEndian.PutUint32(data[20:24], 24)
	binary.LittleEndian.PutUint32(data[28:32], 3)
	img, err := DecodeMipLevel(bytes.NewReader(data), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{3, 4, 5, 255}) {
		t.Fatalf("last mipmap pixel %v", got)
	}
}

func TestCollectionMip(t *testing.T) {
	data := buildDX10DDS(4, 4, 71, 1, make([]byte, 16))
	binary.LittleEndian.PutUint32(data[28:], 2)
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(1)
	if err != nil || info.Kind != picsetgo.EntryMipLevel || info.Level != 1 {
		t.Fatal(info, err)
	}
	img, err := c.Decode(1)
	if err != nil || img.Bounds().Size() != image.Pt(info.Width, info.Height) {
		t.Fatal(img, err)
	}
}
