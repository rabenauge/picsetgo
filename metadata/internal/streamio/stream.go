// Package streamio bounds whole-container buffering and checks cancellation
// between reads and writes. The caller retains ownership of both streams.
package streamio

import (
	"context"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const block = 64 << 10

type reader struct {
	ctx context.Context
	src io.Reader
	b   [1]byte
}

func (r *reader) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, r.ctx.Err()
	}
	for range 100 {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.src.Read(b[:min(len(b), block)])
		if n != 0 || err != nil {
			return n, err
		}
	}
	return 0, io.ErrNoProgress
}

func (r *reader) ReadByte() (byte, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if src, ok := r.src.(io.ByteReader); ok {
		return src.ReadByte()
	}
	_, err := io.ReadFull(r, r.b[:])
	return r.b[0], err
}

// WithContext checks cancellation between reads and rejects stalled readers.
func WithContext(ctx context.Context, src io.Reader) *reader {
	return &reader{ctx: ctx, src: src}
}

func ReadAll(ctx context.Context, src io.Reader) ([]byte, error) {
	if src == nil {
		return nil, errors.New("metadata: missing input stream")
	}
	return imagelimit.ReadInput(WithContext(ctx, src))
}

func Write(ctx context.Context, dst io.Writer, data []byte) error {
	if dst == nil {
		return errors.New("metadata: missing output stream")
	}
	for len(data) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		part := data[:min(len(data), block)]
		n, err := dst.Write(part)
		if err != nil {
			return err
		}
		if n != len(part) {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return ctx.Err()
}
