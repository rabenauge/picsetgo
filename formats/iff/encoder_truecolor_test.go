package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestILBM24PlaneOrderAndMask(t *testing.T) {
	// Use a nonzero origin and a subimage so both coordinate and stride
	// handling are exercised. The last pixel is in a second 16-bit word.
	outer := image.NewNRGBA(image.Rect(-3, 4, 25, 9))
	src := outer.SubImage(image.Rect(-1, 5, 16, 7)).(*image.NRGBA)
	src.SetNRGBA(-1, 5, color.NRGBA{R: 1, G: 128, B: 2, A: 255})
	src.SetNRGBA(15, 5, color.NRGBA{R: 128, G: 1, B: 64, A: 255})
	src.SetNRGBA(7, 6, color.NRGBA{R: 49, G: 127, B: 207}) // hidden RGB beneath the mask
	original := bytes.Clone(outer.Pix)
	for _, compression := range []string{"none", "byterun1"} {
		t.Run(compression, func(t *testing.T) {
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "ilbm", &picsetgo.EncodeOptions{
				FormatOptions: &picsetgo.ILBMEncodeOptions{Planes: 24, Compression: compression},
			})
			if err != nil {
				t.Fatal(err)
			}
			chunks := exportChunks(t, data)
			header := chunks["BMHD"]
			if len(header) != 20 || header[8] != 24 || header[9] != 1 || (header[10] == 1) != (compression == "byterun1") {
				t.Fatalf("BMHD = %x", header)
			}
			if _, ok := chunks["CMAP"]; ok {
				t.Fatal("unexpected palette for direct RGB")
			}
			if compression == "none" {
				wantRow := make([]byte, 25*4)
				wantRow[0], wantRow[15*4], wantRow[17*4] = 0x80, 0x80, 0x80
				wantRow[7*4+2], wantRow[8*4+2], wantRow[22*4+2] = 0x80, 0x80, 0x80
				wantRow[24*4], wantRow[24*4+2] = 0x80, 0x80
				if body := chunks["BODY"]; len(body) != 2*len(wantRow) || !bytes.Equal(body[:len(wantRow)], wantRow) {
					t.Fatalf("incorrect planes, word padding or mask: %x", body)
				}
			}
			out, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for y := range 2 {
				for x := range 17 {
					if got, want := out.At(x, y), src.NRGBAAt(x-1, y+5); got != want {
						t.Fatalf("(%d,%d) = %v, want %v", x, y, got, want)
					}
				}
			}
			if !bytes.Equal(outer.Pix, original) {
				t.Fatal("export changed caller's pixels")
			}
		})
	}
}

func TestILBM24OpaqueBeyondIndexedLimits(t *testing.T) {
	const width = 65535 // largest bitmap width; pageWidth is only a signed WORD
	src := image.NewNRGBA(image.Rect(0, 0, width, 1))
	for x := range width {
		src.SetNRGBA(x, 0, color.NRGBA{R: byte(x), G: byte(x >> 8), B: 1, A: 255})
	}
	out, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Planes: 24}})
	if err != nil {
		t.Fatal(err)
	}
	chunks := exportChunks(t, out)
	if binary.BigEndian.Uint16(chunks["BMHD"]) != width || binary.BigEndian.Uint16(chunks["BMHD"][16:18]) != 0 || chunks["BMHD"][9] != 0 || len(chunks["BODY"]) != 8192*24 {
		t.Fatalf("opaque true-color export: BMHD=%x length=%d", chunks["BMHD"], len(chunks["BODY"]))
	}
	if err := (Encoder{}).Encode(incompleteExportWriter{}, &picsetgo.Image{Image: src}, &picsetgo.ILBMEncodeOptions{Planes: 24}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
}

func TestILBM24RejectsLossySourcesAndIncompatibleOptions(t *testing.T) {
	high := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	high.SetNRGBA64(1, 0, color.NRGBA64{R: 0x0102, A: 0xffff})
	partial := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	partial.SetNRGBA(1, 0, color.NRGBA{A: 254})
	badIndex := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black})
	badIndex.Pix[0] = 17
	for _, src := range []image.Image{high, partial, badIndex,
		&image.NRGBA{Rect: image.Rect(0, 0, 65536, 1)},
		&image.NRGBA{Rect: image.Rect(0, 0, 40000, 40000)},
	} {
		var out bytes.Buffer
		err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: src}, &picsetgo.ILBMEncodeOptions{Planes: 24})
		var validation *picsetgo.EncodeValidationError
		if !errors.As(err, &validation) || out.Len() != 0 {
			t.Fatalf("%T: wrote %d bytes, err=%v", src, out.Len(), err)
		}
	}
	for _, opts := range []picsetgo.ILBMEncodeOptions{
		{Planes: 24, Hardware: "aga"}, {Planes: 24, Interlaced: true}, {Planes: 24, VideoStandard: "ntsc"},
		{Planes: 24, ModeID: "ocs-indexed"}, {Planes: 24, Palette: []color.NRGBA{}}, {Planes: 24, Compression: "other"},
	} {
		var out bytes.Buffer
		err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: partial}, &opts)
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("%+v: wrote %d bytes, err=%v", opts, out.Len(), err)
		}
	}
}

func TestILBM24NativeResave(t *testing.T) {
	for _, tc := range []struct {
		name        string
		camg        []byte
		sourceMask  byte
		editedAlpha byte
		options     *picsetgo.EncodeOptions
	}{
		{name: "all-opaque mask", camg: []byte{0, 2, 0x90, 4}, sourceMask: 1, editedAlpha: 255},
		{name: "absent CAMG"},
		{name: "zero CAMG compressed still", camg: []byte{0, 0, 0, 0},
			options: &picsetgo.EncodeOptions{Animation: picsetgo.AnimationFirstFrame, FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := []byte{0, 2, 0, 1, 0xff, 0xfd, 0, 7, 24, tc.sourceMask, 0, 0, 0, 0, 10, 11, 2, 128, 1, 0}
			chunks := []testChunk{{"BMHD", header}, {"ANNO", []byte("rgb")}}
			if tc.camg != nil {
				chunks = append(chunks, testChunk{"CAMG", tc.camg})
			}
			body := make([]byte, 48)
			if tc.sourceMask != 0 {
				body = append(body, 0xc0, 0)
			}
			input := animTestForm("ILBM", append(chunks, testChunk{"BODY", body})...)
			img, err := picsetgo.Decode(input)
			if err != nil {
				t.Fatal(err)
			}
			clear(input)
			edit := color.NRGBA{R: 13, G: 71, B: 191, A: tc.editedAlpha}
			img.Image.(*image.NRGBA).SetNRGBA(1, 0, edit)
			out, err := picsetgo.EncodeBytes(img, "ilbm", tc.options)
			if err != nil {
				t.Fatal(err)
			}
			saved := exportChunks(t, out)
			header[9] = 1 // retained source mask or a new mask for the edited pixel
			if tc.options != nil {
				header[10] = 1
			}
			if !bytes.Equal(saved["BMHD"], header) || !bytes.Equal(saved["CAMG"], tc.camg) || string(saved["ANNO"]) != "rgb" || saved["CMAP"] != nil {
				t.Fatalf("saved BMHD=%x CAMG=%x ANNO=%q CMAP=%x", saved["BMHD"], saved["CAMG"], saved["ANNO"], saved["CMAP"])
			}
			again, err := picsetgo.Decode(out)
			if err != nil {
				t.Fatal(err)
			}
			if got := again.At(1, 0); got != edit {
				t.Fatalf("edited pixel = %v, want %v", got, edit)
			}
		})
	}
}

func TestILBM24IndexedProfileOverride(t *testing.T) {
	img, err := picsetgo.Decode(makeILBMForTest(t, 1, 1, 24, 0, nil, make([]byte, 48)))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		img  *picsetgo.Image
		opts *picsetgo.EncodeOptions
	}{
		{"explicit indexed hardware", img, &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Hardware: "ocs"}}},
		{"fresh RGB image", &picsetgo.Image{Image: img.Image}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := picsetgo.EncodeBytes(tc.img, "ilbm", tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if planes := exportChunks(t, out)["BMHD"][8]; planes != 1 {
				t.Errorf("saved %d planes, want indexed", planes)
			}
		})
	}
}
