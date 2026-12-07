package atari8

import (
	"context"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type EncodeOptions struct{ FormatID string }

// EncodeContext packs current native indices and registers. It does not approve
// a preview for Strict export; an editor must separately prove its native match.
// For a charset the primary payload is Screen; Charset remains a companion.
func EncodeContext(ctx context.Context, w io.Writer, doc *Decoded, o EncodeOptions) (int64, error) {
	if e := validContext(ctx); e != nil {
		return 0, e
	}
	if nativeexport.NilWriter(w) {
		return 0, errors.New("atari8: missing writer")
	}
	data, e := encodeNative(ctx, doc, o)
	if e != nil {
		return 0, e
	}
	var written int64
	for len(data) > 0 {
		if e = ctx.Err(); e != nil {
			return written, e
		}
		part := data[:min(len(data), 64<<10)]
		n, err := w.Write(part)
		if n < 0 || n > len(part) {
			return written, io.ErrShortWrite
		}
		written += int64(n)
		if err != nil {
			return written, err
		}
		if e = ctx.Err(); e != nil {
			return written, e
		}
		if n != len(part) {
			return written, io.ErrShortWrite
		}
		data = data[n:]
	}
	return written, ctx.Err()
}

func encodeNative(ctx context.Context, d *Decoded, o EncodeOptions) ([]byte, error) {
	if d == nil {
		return nil, errors.New("atari8: missing native document")
	}
	id := o.FormatID
	if id == "" {
		id = d.FormatID
	}
	if e := validateOptions(Options{FormatID: id, ModeID: d.ModeID, Profile: &d.Profile, Components: d.Native}); e != nil {
		return nil, e
	}
	m, e := ModeInfo(id, d.ModeID)
	if e != nil {
		return nil, e
	}
	if id == "atari8.raw" && d.Kind == "charset" && m.Storage == "text" {
		return d.Native.Screen, ctx.Err()
	}
	if d.Kind != "raster" || m.Storage == "text" || d.Width != m.Width || d.Height != m.Height || len(d.Indices) != m.Width*m.Height {
		return nil, errors.New("atari8: noncanonical native raster geometry or indices")
	}
	registers := d.Native.Registers
	if registers == nil {
		registers = defaultRegisters(m.RegisterCount)
	}
	// First occurrence reproduces colors.indexOf, including long explicit arrays.
	var slot [256]uint32
	var seen [256]bool
	for i, c := range registers {
		if i&65535 == 0 {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
		}
		if !seen[c] {
			slot[c], seen[c] = uint32(i), true
		}
	}
	n, offset, tail := m.BytesPerLine*m.Height, 0, 0
	if id == "atari8.pic" {
		offset = 22
	}
	if id == "atari8.gr9" || id == "atari8.mic" {
		tail = 4
	}
	data := make([]byte, offset+n+tail)
	bitmap := data[offset : offset+n]
	for y := 0; y < m.Height; y++ {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		for xb := 0; xb < m.BytesPerLine; xb++ {
			var value uint32
			if m.Storage == "gtia" {
				for x := 0; x < 2; x++ {
					code := d.Indices[y*m.Width+xb*2+x]
					nibble := slot[code]
					if m.ID == "gtia-9" {
						nibble = uint32(code & 15)
					} else if m.ID == "gtia-11" {
						nibble = uint32(code >> 4)
					}
					value |= (nibble & 15) << uint(4-x*4)
				}
			} else {
				pixels := 8 / m.BitsPerPixel
				for x := 0; x < pixels; x++ {
					code := d.Indices[y*m.Width+xb*pixels+x]
					value |= slot[code] << uint((pixels-x-1)*m.BitsPerPixel)
				}
			}
			bitmap[y*m.BytesPerLine+xb] = byte(value)
		}
	}
	switch id {
	case "atari8.gr9":
		data[n] = registerAt(registers, 0)
	case "atari8.mic":
		copy(data[n:], registers[:min(4, len(registers))])
	case "atari8.pic":
		copy(data, []byte{255, 128, 201, 199, 21, 0, 1, 0, 14, 0, 40, 0, 192})
		copy(data[13:17], registers[:min(4, len(registers))])
	}
	return data, ctx.Err()
}
