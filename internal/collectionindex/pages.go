// Package collectionindex indexes independent rasters for collection decoders.
package collectionindex

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo"
)

// Pages walks classic TIFF-style directories. The returned ReaderAt views
// redirect only the first IFD pointer. All other offsets remain absolute.
func Pages(data []byte, order binary.ByteOrder) ([]*Page, error) {
	if len(data) < 8 {
		return nil, io.ErrUnexpectedEOF
	}
	var pages []*Page
	remaining := len(data)
	seen := map[uint32]bool{}
	for off := order.Uint32(data[4:]); off != 0; {
		if off < 8 || off > uint32(len(data)-6) || seen[off] {
			return nil, errors.New("invalid or cyclic page offset")
		}
		if len(pages) == picsetgo.MaxCollectionEntries {
			return nil, picsetgo.ErrDecodeLimit
		}
		seen[off] = true
		next := off + 2 + 12*uint32(order.Uint16(data[off:]))
		if next > uint32(len(data)-4) {
			return nil, io.ErrUnexpectedEOF
		}
		// Even overlapping directories cannot make indexing superlinear.
		remaining -= int(next-off) + 4
		if remaining < 0 {
			return nil, errors.New("overlapping page directories exceed file size")
		}
		r := &Page{reader: bytes.NewReader(data), Tags: data[off+2 : next]}
		order.PutUint32(r.pointer[:], off)
		pages = append(pages, r)
		off = order.Uint32(data[next:])
	}
	if len(pages) == 0 {
		return nil, errors.New("empty page directory")
	}
	return pages, nil
}

// Page exposes validated twelve-byte IFD entries and a page-relative header.
type Page struct {
	reader  *bytes.Reader
	Tags    []byte
	pointer [4]byte
}

func (p *Page) ReadAt(buf []byte, off int64) (int, error) {
	n, err := p.reader.ReadAt(buf, off)
	if n > 0 && off < 8 && off+int64(n) > 4 {
		copy(buf[max(4-off, 0):n], p.pointer[max(off-4, 0):])
	}
	return n, err
}
