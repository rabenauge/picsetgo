package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func exportFixture() *image.NRGBA {
	src := image.NewNRGBA(image.Rect(-3, 5, 14, 7))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{A: 255}), image.Point{}, draw.Src)
	src.SetNRGBA(-2, 5, color.NRGBA{255, 255, 255, 255})
	src.SetNRGBA(13, 5, color.NRGBA{255, 255, 255, 255})
	src.SetNRGBA(-3, 6, color.NRGBA{255, 255, 255, 255})
	src.SetNRGBA(13, 6, color.NRGBA{})
	return src
}

type interruptedExportWriter struct {
	writes int
	err    error
}

func (w *interruptedExportWriter) Write(data []byte) (int, error) {
	if w.writes == 0 {
		return 0, w.err
	}
	w.writes--
	return len(data), nil
}

type incompleteExportWriter struct{}

func (incompleteExportWriter) Write([]byte) (int, error) { return 0, nil }

func TestEncodeILBMPropagatesHeaderAndBodyWriteErrors(t *testing.T) {
	img := &picsetgo.Image{Image: exportFixture()}
	var options *picsetgo.ILBMEncodeOptions
	want := errors.New("output interrupted")
	for _, writes := range []int{0, 8, 9} {
		if err := picsetgo.Encode(&interruptedExportWriter{writes, want}, img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: options}); !errors.Is(err, want) {
			t.Fatalf("after %d writes: %v", writes, err)
		}
	}
	if err := picsetgo.Encode(incompleteExportWriter{}, img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: options}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
}

func exportChunks(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	if len(data) < 12 || string(data[:4]) != "FORM" || string(data[8:12]) != "ILBM" || int(binary.BigEndian.Uint32(data[4:8])) != len(data)-8 {
		t.Fatalf("invalid FORM framing: %x", data)
	}
	chunks := make(map[string][]byte)
	for pos := 12; pos < len(data); {
		if pos+8 > len(data) {
			t.Fatal("truncated chunk header")
		}
		size := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
		end := pos + 8 + size
		if end > len(data) {
			t.Fatal("truncated chunk")
		}
		chunks[string(data[pos:pos+4])] = data[pos+8 : end]
		pos = end + size%2
		if size%2 != 0 && (end >= len(data) || data[end] != 0) {
			t.Fatal("missing zero padding")
		}
	}
	return chunks
}

func TestEncodeILBMWordPaddingMaskAndByteRunRows(t *testing.T) {
	for _, compression := range []string{"none", "byterun1"} {
		t.Run(compression, func(t *testing.T) {
			src := exportFixture()
			original := bytes.Clone(src.Pix)
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src}, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: compression}})
			if err != nil {
				t.Fatal(err)
			}
			chunks := exportChunks(t, dst.Bytes())
			header := []byte{0, 17, 0, 2, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 44, 44, 1, 64, 1, 0}
			body := []byte{0x40, 0, 0x80, 0, 0xff, 0xff, 0x80, 0, 0x80, 0, 0, 0, 0xff, 0xff, 0, 0}
			if compression == "byterun1" {
				header[10] = 1
				body = []byte{3, 0x40, 0, 0x80, 0, 3, 0xff, 0xff, 0x80, 0, 0, 0x80, 0xfe, 0, 3, 0xff, 0xff, 0, 0}
			}
			for id, want := range map[string][]byte{"BMHD": header, "CMAP": {0, 0, 0, 255, 255, 255}, "CAMG": {0, 2, 0x10, 0}, "BODY": body} {
				if !bytes.Equal(chunks[id], want) {
					t.Fatalf("%s = %x, want %x", id, chunks[id], want)
				}
			}
			decoded, err := (Decoder{}).Decode(dst.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < 2; y++ {
				for x := 0; x < 17; x++ {
					got := color.NRGBAModel.Convert(decoded.At(x, y))
					want := src.NRGBAAt(x-3, y+5)
					if got != want {
						t.Fatalf("pixel(%d,%d) = %v, want %v", x, y, got, want)
					}
				}
			}
			if !bytes.Equal(src.Pix, original) {
				t.Fatal("export mutated source pixels")
			}
		})
	}
}

func TestEncodeILBMAPaletteAndNTSCProfile(t *testing.T) {
	palette := make(color.Palette, 256)
	for i := range palette {
		palette[i] = color.NRGBA{uint8(i), uint8(255 - i), 17, 255}
	}
	src := image.NewPaletted(image.Rect(0, 0, 256, 1), palette)
	for i := 0; i < 256; i++ {
		src.SetColorIndex(i, 0, uint8(i))
	}
	var dst bytes.Buffer
	err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src}, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Hardware: "aga", VideoStandard: "ntsc"}})
	if err != nil {
		t.Fatal(err)
	}
	chunks := exportChunks(t, dst.Bytes())
	if !bytes.Equal(chunks["CAMG"], []byte{0, 1, 0x10, 0}) {
		t.Fatalf("NTSC CAMG = %x", chunks["CAMG"])
	}
	if chunks["BMHD"][8] != 8 || chunks["BMHD"][9] != 0 || chunks["BMHD"][14] != 44 || chunks["BMHD"][15] != 52 || binary.BigEndian.Uint16(chunks["BMHD"][18:20]) != 200 {
		t.Fatalf("AGA NTSC BMHD = %x", chunks["BMHD"])
	}
	if len(chunks["CMAP"]) != 768 {
		t.Fatalf("palette bytes = %d", len(chunks["CMAP"]))
	}
	decoded, err := (Decoder{}).Decode(dst.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 256; x++ {
		if decoded.Image.(*image.Paletted).ColorIndexAt(x, 0) != uint8(x) || color.NRGBAModel.Convert(decoded.At(x, 0)) != palette[x] {
			t.Fatalf("AGA palette/index changed at %d", x)
		}
	}
}

func TestEncodeILBMRejectsInvalidNativeSourcesBeforeWriting(t *testing.T) {
	for _, name := range []string{"size", "NTSC height", "too many colors", "off-grid", "partial alpha", "16-bit precision", "hardware", "timing", "compression", "C64 options"} {
		t.Run(name, func(t *testing.T) {
			src := image.NewNRGBA(image.Rect(0, 0, 33, 1))
			draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{A: 255}), image.Point{}, draw.Src)
			img := &picsetgo.Image{Image: src}
			ilbmOpts := &picsetgo.ILBMEncodeOptions{}
			var opts any = ilbmOpts
			switch name {
			case "size":
				img.Image = image.NewNRGBA(image.Rect(0, 0, 321, 1))
			case "NTSC height":
				img.Image = image.NewNRGBA(image.Rect(0, 0, 1, 201))
				ilbmOpts.VideoStandard = "ntsc"
			case "too many colors":
				for x := 0; x < 33; x++ {
					src.SetNRGBA(x, 0, color.NRGBA{uint8(x%16) * 17, uint8(x/16) * 17, 0, 255})
				}
			case "off-grid":
				src.SetNRGBA(0, 0, color.NRGBA{1, 0, 0, 255})
			case "partial alpha":
				src.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 128})
			case "16-bit precision":
				p := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
				p.SetNRGBA64(0, 0, color.NRGBA64{R: 1, A: 65535})
				img.Image = p
			case "hardware":
				ilbmOpts.Hardware = "other"
			case "timing":
				ilbmOpts.VideoStandard = "other"
			case "compression":
				ilbmOpts.Compression = "other"
			case "C64 options":
				opts = &picsetgo.C64EncodeOptions{}
			}
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, img, "ilbm", &picsetgo.EncodeOptions{FormatOptions: opts})
			var validation *picsetgo.EncodeValidationError
			if (name == "C64 options" && !errors.Is(err, picsetgo.ErrInvalidEncodeOptions)) || (name != "C64 options" && !errors.As(err, &validation)) || dst.Len() != 0 {
				t.Fatalf("error=%v written=%d", err, dst.Len())
			}
		})
	}
}

func TestEncodeILBMLowresProfiles(t *testing.T) {
	for _, hardware := range []string{"ocs", "ecs", "aga"} {
		for _, standard := range []string{"pal", "ntsc"} {
			for _, compression := range []string{"none", "byterun1"} {
				t.Run(hardware+"/"+standard+"/"+compression, func(t *testing.T) {
					height, aspectY, modeID := 256, byte(44), uint32(0x00021000)
					if standard == "ntsc" {
						height, aspectY, modeID = 200, 52, 0x00011000
					}
					src := image.NewPaletted(image.Rect(0, 0, 320, height), color.Palette{color.Black, color.White})
					// Exercise full-width rows and each boundary of the selected page.
					for y := 0; y < height; y++ {
						for x := 0; x < 320; x++ {
							src.SetColorIndex(x, y, uint8((x+y)%2))
						}
					}
					data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{
						Hardware: hardware, VideoStandard: standard, Compression: compression,
					}})
					if err != nil {
						t.Fatal(err)
					}
					chunks := exportChunks(t, data)
					header := chunks["BMHD"]
					if binary.BigEndian.Uint32(chunks["CAMG"]) != modeID || header[14] != 44 || header[15] != aspectY || binary.BigEndian.Uint16(header[16:18]) != 320 || int(binary.BigEndian.Uint16(header[18:20])) != height {
						t.Fatalf("wrong Lowres profile: BMHD=%x CAMG=%x", header, chunks["CAMG"])
					}
					decoded, err := (Decoder{}).Decode(data)
					if err != nil {
						t.Fatal(err)
					}
					if decoded.Bounds() != src.Bounds() || !bytes.Equal(decoded.Image.(*image.Paletted).Pix, src.Pix) {
						t.Fatal("Lowres page pixels changed during roundtrip")
					}
				})
			}
		}
	}
}

func TestEncodeILBMRejectsInvalidPaletteBeforeWriting(t *testing.T) {
	for _, name := range []string{"nil color", "typed nil color", "missing index"} {
		t.Run(name, func(t *testing.T) {
			src := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black})
			switch name {
			case "nil color":
				src.Palette[0] = nil
			case "typed nil color":
				src.Palette[0] = (*color.RGBA)(nil)
			case "missing index":
				src.Pix[0] = 1
			}
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src}, "ilbm", nil)
			var validation *picsetgo.EncodeValidationError
			if !errors.As(err, &validation) || dst.Len() != 0 {
				t.Fatalf("error=%v written=%d", err, dst.Len())
			}
		})
	}
}
