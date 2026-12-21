// Copyright (c) 2026, go-images. See docs/licenses/go-images-psd-LICENSE.
// Header layout and palette decoding adapted from go-images/psd.
package psd

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Subsections share a single position, including when reading from a pipe.
type input struct {
	limits picsetgo.DecodeLimits
	io.Reader
	seeker    io.Seeker
	ctx       context.Context
	pos       int64
	knownSize bool
}

type cursor struct {
	*input
	end int64
}

func openCursor(ctx context.Context, r io.Reader) (*cursor, error) {
	if ctx == nil || r == nil {
		return nil, errors.New("psd: nil context or reader")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s := &input{Reader: r, ctx: ctx}
	c := &cursor{input: s, end: imagelimit.MaxBytes}
	if seeker, ok := r.(io.Seeker); ok {
		start, err := seeker.Seek(0, io.SeekCurrent)
		if err != nil {
			// Pipes and sockets also implement os.File.Seek.
			return c, nil
		}
		end, err := seeker.Seek(0, io.SeekEnd)
		if err != nil {
			if _, restoreErr := seeker.Seek(start, io.SeekStart); restoreErr != nil {
				return nil, restoreErr
			}
			return c, nil
		}
		if _, err = seeker.Seek(start, io.SeekStart); err != nil {
			return nil, err
		}
		if start < 0 || end < start {
			return nil, errors.New("psd: invalid input extent")
		}
		if end-start > imagelimit.MaxBytes {
			return nil, imagelimit.ErrInputTooLarge
		}
		s.seeker, s.knownSize, c.end = seeker, true, end-start
	}
	return c, nil
}

func (c *cursor) remaining() int64 { return c.end - c.pos }
func (c *cursor) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if c.remaining() == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > c.remaining() {
		p = p[:c.remaining()]
	}
	n, err := c.input.Reader.Read(p)
	c.pos += int64(n)
	if n == 0 && err == nil {
		return 0, io.ErrNoProgress
	}
	return n, err
}

func (c *cursor) section(n int64) (*cursor, error) {
	if n < 0 || n > c.remaining() {
		return nil, io.ErrUnexpectedEOF
	}
	return &cursor{c.input, c.pos + n}, nil
}

func (c *cursor) skip(n int64) error {
	if err := c.ctx.Err(); err != nil {
		return err
	}
	if n < 0 || n > c.remaining() {
		return io.ErrUnexpectedEOF
	}
	if n == 0 {
		return nil
	}
	if c.seeker != nil {
		_, err := c.seeker.Seek(n, io.SeekCurrent)
		if err == nil {
			c.pos += n
		}
		return err
	}
	_, err := io.CopyN(io.Discard, c, n)
	return err
}

func (c *cursor) length(wide bool) (int64, error) {
	var b [8]byte
	if !wide {
		_, err := io.ReadFull(c, b[:4])
		return int64(binary.BigEndian.Uint32(b[:4])), err
	}
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return 0, err
	}
	n := binary.BigEndian.Uint64(b[:])
	if n > uint64(c.remaining()) {
		return 0, io.ErrUnexpectedEOF
	}
	return int64(n), nil
}

type header struct {
	version, channels, width, height, depth, mode int
	ctx                                           context.Context
}

func readHeader(c *cursor) (header, error) {
	var b [26]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return header{}, err
	}
	if string(b[:4]) != "8BPS" {
		return header{}, image.ErrFormat
	}
	be := binary.BigEndian
	h := header{version: int(be.Uint16(b[4:])), channels: int(be.Uint16(b[12:])), depth: int(be.Uint16(b[22:])), mode: int(be.Uint16(b[24:])), ctx: c.ctx}
	limit := uint32(30000)
	switch h.version {
	case 1:
	case 2:
		limit = 300000
	default:
		return h, fmt.Errorf("psd: unsupported container version %d", h.version)
	}
	width, height := be.Uint32(b[18:]), be.Uint32(b[14:])
	if width == 0 || height == 0 || width > limit || height > limit {
		return h, fmt.Errorf("psd: invalid document dimensions %d × %d", width, height)
	}
	h.width, h.height = int(width), int(height)
	if h.channels < 1 || h.channels > 56 {
		return h, fmt.Errorf("psd: invalid channel count %d", h.channels)
	}
	if b[6] != 0 || b[7] != 0 || be.Uint32(b[8:]) != 0 {
		return h, errors.New("psd: nonzero reserved header bytes")
	}
	return h, nil
}
