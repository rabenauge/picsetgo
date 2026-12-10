package cameraraw

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// ErrLimit indicates that a directory, metadata or preview work budget was exceeded.
var ErrLimit = errors.New("camera RAW preview: work limit exceeded")

type sourceError struct{ error }

func (e *sourceError) Unwrap() error { return e.error }
func fatalError(err error) bool {
	var se *sourceError
	return errors.As(err, &se) || errors.Is(err, ErrLimit) || errors.Is(err, imagelimit.ErrInputTooLarge) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

type budgetReader struct {
	ctx   context.Context
	r     io.ReaderAt
	left  int64
	calls int
}

func (b *budgetReader) ReadAt(p []byte, off int64) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > b.left || b.calls >= 262144 {
		return 0, ErrLimit
	}
	b.calls++
	n, err := b.r.ReadAt(p, off)
	b.left -= int64(n)
	if err != nil && err != io.EOF {
		err = &sourceError{err}
	}
	return n, err
}

type source struct {
	r    io.ReaderAt
	size int64
	ctx  context.Context
}

func newSource(ctx context.Context, r io.ReaderAt, size int64) (*source, error) {
	if ctx == nil || r == nil || size < 0 {
		return nil, errors.New("camera RAW: invalid source")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return &source{&budgetReader{ctx: ctx, r: r, left: imagelimit.MaxBytes}, size, ctx}, nil
}

func (s *source) section(off, n int64) (*source, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if off < 0 || n < 0 || off > s.size || n > s.size-off {
		return nil, io.ErrUnexpectedEOF
	}
	return &source{io.NewSectionReader(s.r, off, n), n, s.ctx}, nil
}
func (s *source) read(off, n int64) ([]byte, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if off < 0 || n < 0 || off > s.size || n > s.size-off {
		return nil, io.ErrUnexpectedEOF
	}
	if n > 16<<20 {
		return nil, ErrLimit
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	got, err := s.r.ReadAt(buf, off)
	if got != len(buf) && err == nil {
		err = io.ErrUnexpectedEOF
	}
	return buf, err
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	for range 100 {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := r.Reader.Read(p)
		if n != 0 || err != nil || len(p) == 0 {
			return n, err
		}
	}
	return 0, io.ErrNoProgress
}

func openSource(ctx context.Context, r io.Reader) (*source, error) {
	if ctx == nil || r == nil {
		return nil, errors.New("camera RAW: nil context or reader")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if seek, ok := r.(io.Seeker); ok {
		if _, hasReadAt := r.(io.ReaderAt); !hasReadAt {
			r = struct {
				contextReader
				io.Seeker
			}{contextReader{ctx, r}, seek}
		}
	}
	section, err := imagelimit.SeekableSection(r)
	if err != nil {
		return nil, err
	}
	if section != nil {
		return newSource(ctx, section, section.Size())
	}
	data, err := imagelimit.ReadInput(contextReader{ctx, r})
	if err != nil {
		return nil, err
	}
	return newSource(ctx, bytes.NewReader(data), int64(len(data)))
}

type document struct {
	previewErr error
	format     string
	candidates []candidate
	meta       map[string]any
	warnings   []string
}
type candidate struct {
	offset, length             int64
	kind, origin               string
	raster                     func() (io.ReaderAt, int64, error)
	orientation, width, height int
}
