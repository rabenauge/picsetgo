package gnf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/gnf"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/textureexport"
)

// Encoder writes one thin-tiled RGBA8 or BC texture.
type Encoder struct{}

// EncodeOptions controls compression, mipmap generation and the transfer function tag.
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
	info.Description = "PlayStation 4 GNF RGBA8 or BC1–BC7 texture with optional mipmaps"
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16}
}

// Encode writes the primary image as a single-level texture.
func Encode(w io.Writer, img image.Image) error {
	if v, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, v, "gnf", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "gnf", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts EncodeOptions
	if options != nil {
		o, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: expected *gnf.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if o != nil {
			opts = *o
		}
	}
	src, err := textureexport.Options(opts).Prepare("GNF", w, img)
	if err != nil {
		return err
	}
	t, selectors := descriptor(src)
	f := t.Format()
	levels, size, err := layout(t, f)
	if err != nil {
		return err
	}
	h, err := header(t, selectors, size)
	if err != nil {
		return err
	}
	if err := nativeexport.Write(w, h[:]); err != nil {
		return err
	}
	out := bufio.NewWriter(w)
	if err := src.WriteLevels(func(i int, encode textureexport.Element) error {
		return writeLevel(out, levels[i], f, encode)
	}); err != nil {
		return err
	}
	return out.Flush()
}

func descriptor(src textureexport.Source) (native.Texture, uint32) {
	pad := src.Levels > 1
	t := native.Texture{Width: src.Width, Height: src.Height, Levels: src.Levels, Faces: 1, TileMode: native.Thin1D, Pad: pad}
	selectors := uint32(0xfac)
	switch src.Compression {
	case "rgba8":
		t.ID = 10
	case "bc1":
		t.ID = 35
	case "bc2":
		t.ID = 36
	case "bc3":
		t.ID = 37
	case "bc4":
		t.ID, selectors = 38, 0x204
	case "bc5":
		t.ID, selectors = 39, 0x22c
	case "bc6h", "bc6h-sf16":
		t.ID, selectors = 40, 0x3ac
		t.Channels[3] = 1
		if src.Compression == "bc6h-sf16" {
			t.Number = 1
		}
	case "bc7":
		t.ID = 41
	}
	if src.SRGB {
		t.Number = 9
	}
	tile := 8 * src.Block
	t.Pitch = (padded(src.Width, pad) + tile - 1) &^ (tile - 1)
	return t, selectors
}

func header(t native.Texture, selectors uint32, size int64) ([256]byte, error) {
	var h [256]byte
	if size+int64(len(h)) > imagelimit.MaxBytes {
		return h, errors.New("GNF output exceeds size limit")
	}
	copy(h[:], "GNF ")
	put := binary.LittleEndian.PutUint32
	put(h[4:], uint32(len(h)-8))
	h[8], h[9], h[10] = 2, 1, 8
	put(h[12:], uint32(size)+uint32(len(h)))
	put(h[20:], 8|t.ID<<20|t.Number<<26)
	put(h[24:], uint32(t.Width-1)|uint32(t.Height-1)<<14|7<<28)
	// Channel selectors, memory type bit and 2D resource type.
	flags := uint32(0x94000000) | selectors | t.TileMode<<20 | uint32(t.Levels-1)<<16
	if t.Pad {
		flags |= 1 << 25
	}
	put(h[28:], flags)
	put(h[32:], uint32(t.Pitch-1)<<13)
	put(h[44:], uint32(size))
	return h, nil
}

// A tile contains 64 elements, each a pixel or a 4x4 compressed block.
// Edge blocks replicate their last valid texel. Unused elements stay zero.
func writeLevel(w io.Writer, s surface, f native.Format, encode func([]byte, int, int)) error {
	tile := make([]byte, 64*f.Bytes)
	for y := 0; y < s.rows; y += 8 {
		for x := 0; x < s.pitch; x += 8 {
			clear(tile)
			for j := 0; j < 8 && (y+j)*f.Block < s.height; j++ {
				for i := 0; i < 8 && (x+i)*f.Block < s.width; i++ {
					k := f.Bytes * morton(i, j)
					encode(tile[k:k+f.Bytes], (x+i)*f.Block, (y+j)*f.Block)
				}
			}
			if err := nativeexport.Write(w, tile); err != nil {
				return err
			}
		}
	}
	return nil
}
