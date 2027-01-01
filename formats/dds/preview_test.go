package dds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/previewscale"
)

func TestBlockPreviewMatchesBaseLevel(t *testing.T) {
	const w, h = 103, 67
	blocks := make([]byte, ((w+3)/4)*((h+3)/4)*16)
	rand.NewChaCha8([32]byte{51}).Read(blocks)
	small := blocks[:len(blocks)/2]
	for name, data := range map[string][]byte{
		"bc1":           buildDXT1DDS(w, h, small),
		"bc2":           buildAlphaDDS("DXT3", w, h, blocks),
		"bc3":           buildAlphaDDS("DXT5", w, h, blocks),
		"bc4":           buildDX10DDS(w, h, 81, 0, small),
		"bc5":           buildDX10DDS(w, h, 83, 0, blocks),
		"bc7":           buildDX10DDS(w, h, 98, 1, blocks),
		"swizzled":      buildAlphaDDS("RXGB", w, h, blocks),
		"premultiplied": buildAlphaDDS("DXT4", w, h, blocks),
		"opaque":        buildDX10DDS(w, h, 77, 3, blocks),
		"srgb":          buildDX10DDS(w, h, 78, 2, blocks),
	} {
		t.Run(name, func(t *testing.T) {
			base, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			o := picsetgo.PreviewOptions{MaxWidth: 16, MaxHeight: 16}
			want := previewscale.Shrink(base.Image, previewscale.Fit(base.Bounds().Size(), image.Pt(16, 16)))
			got, err := picsetgo.DecodePreviewBytes(t.Context(), data, o)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Meta, base.Meta) || got.Bounds() != want.Bounds() || !bytes.Equal(got.Image.(*image.NRGBA).Pix, want.Pix) {
				t.Fatal("preview differs from scaled base level")
			}
			if _, err := picsetgo.DecodePreviewBytes(t.Context(), data[:len(data)-1], o); err == nil {
				t.Fatal("accepted truncated final block")
			}
			o.MaxDecodedBytes = w*h*4 - 1
			if _, err := picsetgo.DecodePreviewBytes(t.Context(), data, o); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatalf("source budget: %v", err)
			}
		})
	}
}

func TestBlockPreviewUsesOriginalMip(t *testing.T) {
	// Mip 0 is red, mip 1 is green. The optimized decoder must return
	// the reduced base image before the generic scaler gets involved.
	red := buildDXT1Block(0xf800, 0, [16]uint8{})
	green := buildDXT1Block(0x07e0, 0, [16]uint8{})
	data := buildDXT1DDS(64, 64, append(bytes.Repeat(red, 256), bytes.Repeat(green, 64)...))
	binary.LittleEndian.PutUint32(data[28:], 2)
	opts := picsetgo.PreviewOptions{MaxWidth: 8, MaxHeight: 8}
	got, err := (Decoder{}).Preview(t.Context(), data, opts)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Size() != image.Pt(8, 8) || got.Meta["mipmapLevel"] != 0 || !bytes.Equal(got.Image.(*image.NRGBA).Pix, bytes.Repeat([]byte{255, 0, 0, 255}, 64)) {
		t.Fatal("expected an 8x8 red base-level preview")
	}
	opts.FullSize = true
	full, err := picsetgo.DecodePreviewBytes(t.Context(), data, opts)
	if err != nil || full.Bounds().Size() != image.Pt(64, 64) {
		t.Fatalf("full size: %v", err)
	}
}
