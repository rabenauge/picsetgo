// Package bmp reads Windows bitmap headers and embedded color profiles.
// Linked profiles are reported as native bytes and never opened.
package bmp

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dibinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter inspects BMP metadata without decoding the raster.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "bmp", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"BMP", "DIB", "ICC"}, Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.PixelsPerMeter: {Read: true}}}.Describe()
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if src == nil {
		return nil, errors.New("bmp: missing input")
	}
	r := streamio.WithContext(ctx, src)
	var file [14]byte
	if _, err := io.ReadFull(r, file[:]); err != nil {
		return nil, err
	}
	off := binary.LittleEndian.Uint32(file[10:])
	if string(file[:2]) != "BM" || off <= 14 || off > imagelimit.MaxBytes {
		return nil, errors.New("invalid BMP header or pixel offset")
	}
	h, err := dib.Inspect(r, dib.Options{PixelOffset: int(off) - 14})
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "bmp", Native: []metadata.NativeBlock{{Standard: "BMP", Name: "BITMAPFILEHEADER", Data: file[:]}}}
	dibinfo.Fill(m, h)
	m.Technical.MIMEType = "image/bmp"
	if binary.LittleEndian.Uint32(h.Raw) == 124 {
		if err := profile(r, m, h); err != nil {
			return nil, err
		}
	}
	return m.WithDetails(), ctx.Err()
}

func profile(r io.Reader, m *metadata.Metadata, h dib.Info) error {
	b, le := h.Raw, binary.LittleEndian
	const embedded, linked = 0x4d424544, 0x4c494e4b
	kind := le.Uint32(b[56:])
	if kind != embedded && kind != linked {
		return nil
	}
	off, n := int64(le.Uint32(b[112:])), int64(le.Uint32(b[116:]))
	if off < int64(len(b)) || n == 0 || n > metadata.MaxICCSize || off+n > imagelimit.MaxBytes-14 {
		return fmt.Errorf("%w: invalid BMP profile range", metadata.ErrUnsupported)
	}
	// A profile may appear in a gap before pixels or after the encoded
	// bitmap. Never trust a profile pointer into the color table or raster.
	start := int64(h.PixelOffset)
	tableEnd := int64(len(b))
	if h.Depth > 8 {
		tableEnd += 4 * int64(le.Uint32(b[32:]))
	}
	if off < tableEnd {
		return errors.New("BMP profile overlaps color table")
	}
	if off+n > start {
		size := int64(le.Uint32(b[20:]))
		if comp := le.Uint32(b[16:]); comp != 1 && comp != 2 {
			size = ((int64(h.Width)*int64(h.Depth) + 31) / 32) * 4 * int64(h.Height)
		}
		if size == 0 || off < start+size {
			return errors.New("BMP profile overlaps pixel data or RLE size is unknown")
		}
	}
	if _, err := io.CopyN(io.Discard, r, off-int64(len(b))); err != nil {
		return err
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	block := metadata.NativeBlock{Standard: "DIB", Name: "LinkedProfile", Data: data}
	if kind == embedded {
		block.Standard, block.Name = "ICC", "ICCProfile"
		if err := metadata.ValidateICCProfile(data, m.Technical.ColorModel); err != nil {
			m.Warnings = append(m.Warnings, "BMP: invalid embedded ICC profile")
		}
	}
	m.Native = append(m.Native, block)
	return nil
}
