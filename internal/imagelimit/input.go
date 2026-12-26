package imagelimit

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

var ErrInputTooLarge = fmt.Errorf("picsetgo: input exceeds the %d MiB size limit", MaxBytes>>20)

// InputSection exposes the remaining input as a bounded ReaderAt. A nil
// section means the source does not support seeking.
func InputSection(r io.Reader) (*io.SectionReader, error) {
	source, ok := r.(interface {
		io.ReaderAt
		io.Seeker
	})
	if !ok {
		return nil, nil
	}
	start, err := source.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, nil
	}
	end, err := source.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, nil
	}
	if _, err := source.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	size := max(0, end-start)
	if size > MaxBytes {
		return nil, ErrInputTooLarge
	}
	return io.NewSectionReader(source, start, size), nil
}

// ReadInput buffers at most one byte beyond MaxBytes to distinguish a complete
// input at the limit from a longer stream with the same prefix.
func ReadInput(r io.Reader) ([]byte, error) {
	return readInput(r, MaxBytes)
}

func readInput(r io.Reader, limit int) ([]byte, error) {
	if r == nil {
		return nil, errors.New("picsetgo: nil reader")
	}
	// These in-memory readers know their exact remaining length. Allocate
	// owned storage once while preserving the stream's final position.
	var size int
	switch src := r.(type) {
	case *bytes.Reader:
		size = src.Len()
	case *bytes.Buffer:
		if src.Len() <= limit {
			b := append([]byte{}, src.Bytes()...)
			src.Reset()
			return b, nil
		}
		size = src.Len()
	case *strings.Reader:
		size = src.Len()
	default:
		size = -1
	}
	if size >= 0 {
		if size > limit {
			_, err := io.CopyN(io.Discard, r, int64(limit)+1)
			if err != nil {
				return nil, err
			}
			return nil, ErrInputTooLarge
		}
		b := make([]byte, size)
		_, err := io.ReadFull(r, b)
		return b, err
	}
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, ErrInputTooLarge
	}
	return data, nil
}

// ReadTail retains only the last nbytes of a bounded forward-only stream.
func ReadTail(r io.Reader, nbytes int) ([]byte, int64, error) {
	if nbytes < 1 || nbytes > MaxBytes {
		return nil, 0, errors.New("invalid footer size")
	}
	if r == nil {
		return nil, 0, errors.New("missing input")
	}
	buf := make([]byte, 32<<10)
	tail := make([]byte, nbytes)
	var size int64
	for {
		n, err := io.ReadFull(r, buf)
		size += int64(n)
		if size > MaxBytes {
			return nil, 0, ErrInputTooLarge
		}
		if n >= nbytes {
			copy(tail, buf[n-nbytes:n])
		} else {
			copy(tail, tail[n:])
			copy(tail[nbytes-n:], buf[:n])
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return tail, size, nil
		}
		if err != nil {
			return nil, 0, err
		}
	}
}
