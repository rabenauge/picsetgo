package basis

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// The 13×9 gradient and its mipmaps were compressed with Binomial basisu
// v2.50 and decoded to cTFRGBA32 by its independent C++ transcoder.
func TestBasisReferenceMips(t *testing.T) {
	for _, tc := range []struct {
		name, format string
		sums         []string
	}{
		{"etc1s", "ETC1S", []string{
			"d2a62c0c1444e918e3a24154d7c5cf203ff8411ceb06748edfc52dceaf100f08",
			"78decfd8325b9ffdf9be078ccb492ec2cd8bb1c9ab2259e0d0a2217ef5b8b565",
			"ad5a5ff8c218c472bbe3fee99784b5e7d8f50e2ed4c14c5aa513a108c79284be",
			"1ac47a80266ad18e9bd7d11259e5b7480489d307d86f7ad4f76d6126ea0b2596",
		}}, {"uastc", "UASTC", []string{
			"a37950fea6af587a0de42d6a34adec862c40f87571884f01c3cfe4ac3351f965",
			"0ba05290dbb134cf9aa7a501822ddff57c7b106d8bef1ee3dae98af725de227c",
			"287d0f7b2d287667959c12c8afadf866b3a15f5ee86998e10ba5540aff270229",
			"fc461f960d127695ac37b0a8912cf3b0276d5f2efd599b59f905fb823398a8b2",
		}},
	} {
		b, err := os.ReadFile("testdata/" + tc.name + ".basis")
		if err != nil {
			t.Fatal(err)
		}
		descriptor := binary.LittleEndian.Uint32(b[65:])
		cfg, err := DecodeConfig(bytes.NewReader(b[:descriptor+sliceSize]))
		if err != nil || cfg.Width != 13 || cfg.Height != 9 {
			t.Fatal(cfg, err)
		}
		for level, want := range tc.sums {
			img, err := DecodeMipLevel(bytes.NewReader(b), level)
			if err != nil {
				t.Fatal(level, err)
			}
			if img.Meta["pixelFormat"] != tc.format || img.Meta["mipmapLevel"] != level {
				t.Fatal(img.Meta)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(img.Image.(*image.NRGBA).Pix)); got != want {
				t.Fatalf("%s level %d: %s want %s", tc.name, level, got, want)
			}
		}
		if _, err := DecodeMipLevel(bytes.NewReader(b), len(tc.sums)); err == nil {
			t.Fatal("accepted missing mip")
		}
		if _, err := (Decoder{}).Decode(b[:len(b)-1]); err == nil {
			t.Fatal("accepted truncation")
		}
		b[len(b)-1] ^= 1
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Fatal("accepted bad CRC")
		}
	}
}

func TestBasisSliceValidationAndFlip(t *testing.T) {
	data, err := os.ReadFile("testdata/uastc.basis")
	if err != nil {
		t.Fatal(err)
	}
	desc := int(binary.LittleEndian.Uint32(data[65:]))
	withChecksums := func(b []byte) {
		binary.LittleEndian.PutUint16(b[12:], checksum(b[headerSize:]))
		binary.LittleEndian.PutUint16(b[6:], checksum(b[8:headerSize]))
	}
	for _, tc := range []struct {
		name string
		edit func([]byte)
	}{
		{"external codebook", func(b []byte) { b[21] |= flagExternalBooks }},
		{"volume", func(b []byte) { b[23] = 4 }},
		{"unsupported format", func(b []byte) { b[20] = 2 }},
		{"slice outside file", func(b []byte) { binary.LittleEndian.PutUint32(b[desc+13:], 0xffffffff) }},
		{"slice overlaps index", func(b []byte) { binary.LittleEndian.PutUint32(b[desc+13:], uint32(desc)) }},
		{"inconsistent block count", func(b []byte) { b[desc+9]++ }},
		{"inconsistent mip width", func(b []byte) { b[desc+sliceSize+5]-- }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bytes.Clone(data)
			tc.edit(b)
			withChecksums(b)
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid texture")
			}
		})
	}
	original, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	data[21] |= flagFlipped
	withChecksums(data)
	flipped, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for y := range flipped.Bounds().Dy() {
		for x := range flipped.Bounds().Dx() {
			if flipped.At(x, y) != original.At(x, original.Bounds().Dy()-1-y) {
				t.Fatal("incorrect vertical flip", x, y)
			}
		}
	}
}

func TestCollectionMip(t *testing.T) {
	data, err := os.ReadFile("testdata/etc1s.basis")
	if err != nil {
		t.Fatal(err)
	}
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
