package dds

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/textureexport"
)

// Encoder writes a single 2D DDS texture with a DX10 header.
type Encoder struct{}

// EncodeOptions controls storage, mip generation and the input transfer function.
type EncodeOptions struct {
	// Compression accepts rgba8 (default), bc1, bc2, bc3, bc4, bc5,
	// bc6h, bc6h-sf16 or bc7. BC4 and BC5 store linear UNORM samples.
	Compression string
	Mipmaps     int   // Additional levels after the base image.
	SRGB        *bool // Nil preserves DDS/GNF/BNTX or linear KTX2 input, otherwise defaults to sRGB.
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "DirectDraw Surface DX10 RGBA8 or BC1–BC7 texture with optional mipmaps"
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16}
}

// Encode writes the primary image as uncompressed RGBA8 without mipmaps.
func Encode(w io.Writer, img image.Image) error {
	if v, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, v, "dds", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "dds", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts EncodeOptions
	if options != nil {
		o, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: expected *dds.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if o != nil {
			opts = *o
		}
	}
	src, err := textureexport.Options(opts).Prepare("DDS", w, img)
	if err != nil {
		return err
	}
	h, err := encodeHeader(src)
	if err != nil {
		return err
	}
	if err := nativeexport.Write(w, h[:]); err != nil {
		return err
	}
	// DDS stores tightly packed scanlines or rows of 4x4 blocks, largest
	// level first. Reuse the base row buffer for all smaller levels.
	buf := make([]byte, ddsPitch(src, src.Width))
	return src.WriteLevels(func(level int, encode textureexport.Element) error {
		width, height := max(1, src.Width>>level), max(1, src.Height>>level)
		row := buf[:ddsPitch(src, width)]
		for y := 0; y < height; y += src.Block {
			for x, k := 0, 0; x < width; x, k = x+src.Block, k+src.Bytes {
				encode(row[k:k+src.Bytes], x, y)
			}
			if err := nativeexport.Write(w, row); err != nil {
				return err
			}
		}
		return nil
	})
}

func ddsPitch(src textureexport.Source, width int) int {
	return (width + src.Block - 1) / src.Block * src.Bytes
}

func encodeHeader(src textureexport.Source) ([ddsfile.DX10End]byte, error) {
	var h [ddsfile.DX10End]byte
	dxgi := map[string]uint32{"rgba8": 28, "bc1": 71, "bc2": 74, "bc3": 77, "bc4": 80, "bc5": 83, "bc6h": 95, "bc6h-sf16": 96, "bc7": 98}[src.Compression]
	if dxgi == 0 {
		return h, errors.New("unsupported DDS texture layout")
	}
	if src.SRGB {
		_, dxgi, _ = ddsfile.SRGBPair(dxgi)
	}
	alpha := uint32(1) // Straight
	switch src.Compression {
	case "bc4", "bc5", "bc6h", "bc6h-sf16":
		alpha = 3 // Opaque
	}
	flags, caps := uint32(0x1007), uint32(0x1000) // DDSD_CAPS | HEIGHT | WIDTH | PIXELFORMAT, DDSCAPS_TEXTURE
	if src.Levels > 1 {
		flags |= 0x20000 // DDSD_MIPMAPCOUNT
		caps |= 0x400008 // DDSCAPS_MIPMAP | DDSCAPS_COMPLEX
	}
	total := int64(len(h))
	pitch := ddsPitch(src, src.Width)
	for i := range src.Levels {
		width, height := max(1, src.Width>>i), max(1, src.Height>>i)
		size := ddsPitch(src, width) * ((height + src.Block - 1) / src.Block)
		total += int64(size)
		if i == 0 && src.Block > 1 {
			pitch = size
		}
	}
	if total > imagelimit.MaxBytes {
		return h, errors.New("DDS output exceeds size limit")
	}
	if src.Block > 1 {
		flags |= ddsfile.LinearFlag
	} else {
		flags |= ddsfile.PitchFlag
	}
	put := binary.LittleEndian.PutUint32
	copy(h[:], ddsfile.Magic)
	put(h[4:], 124)
	put(h[8:], flags)
	put(h[12:], uint32(src.Height))
	put(h[16:], uint32(src.Width))
	put(h[20:], uint32(pitch))
	put(h[28:], uint32(src.Levels))
	put(h[76:], 32)
	put(h[80:], ddsfile.FourCCFlag)
	copy(h[84:], "DX10")
	put(h[108:], caps)
	put(h[128:], dxgi)
	put(h[132:], ddsfile.Dimension2D)
	put(h[140:], 1)
	put(h[144:], alpha)
	return h, nil
}
