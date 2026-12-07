package imagelimit

import (
	"errors"
	"io"
	"sync"
)

// SeekableSection also supports readers with Seek but without ReadAt. Each
// emulated ReadAt restores the position, including on a failed read.
func SeekableSection(r io.Reader) (*io.SectionReader, error) {
	if _, ok := r.(io.ReaderAt); ok {
		return InputSection(r)
	}
	rs, ok := r.(io.ReadSeeker)
	if !ok {
		return nil, nil
	}
	return InputSection(&seekingReaderAt{ReadSeeker: rs})
}

type seekingReaderAt struct {
	io.ReadSeeker
	mu sync.Mutex
}

func (r *seekingReaderAt) ReadAt(buf []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pos, err := r.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	_, err = r.Seek(off, io.SeekStart)
	var n int
	if err == nil {
		n, err = io.ReadFull(r.ReadSeeker, buf)
		if err == io.ErrUnexpectedEOF {
			err = io.EOF
		}
	}
	_, restoreErr := r.Seek(pos, io.SeekStart)
	if restoreErr != nil {
		return n, errors.Join(err, restoreErr)
	}
	return n, err
}
