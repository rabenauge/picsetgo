// Package pcxfile reads PCX headers and DCX page directories without decoding pixels.
package pcxfile

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	DCXMagic      = "\xb1\x68\xde\x3a"
	DirectorySize = 4 + 1024*4
)

type Page struct {
	Start, End int
}

// Directory accepts both padded and compact offset tables. A full table
// can use all 1024 slots. Shorter tables end with a zero offset.
func Directory(prefix []byte, size int) ([]Page, error) {
	if len(prefix) < 4 || string(prefix[:4]) != DCXMagic {
		return nil, errors.New("not a DCX file")
	}
	var pages []Page
	for pos := 4; pos < DirectorySize; pos += 4 {
		if pos+4 > len(prefix) || len(pages) > 0 && pos+4 > pages[0].Start {
			return nil, errors.New("truncated DCX directory")
		}
		offset := binary.LittleEndian.Uint32(prefix[pos:])
		if offset == 0 {
			break
		}
		if uint64(offset)+HeaderSize > uint64(size) || offset < 12 {
			return nil, fmt.Errorf("invalid DCX page %d offset %d", len(pages), offset)
		}
		start := int(offset)
		if len(pages) > 0 {
			prev := &pages[len(pages)-1]
			if start < prev.Start+HeaderSize {
				return nil, fmt.Errorf("overlapping or unordered DCX page %d", len(pages))
			}
			prev.End = start
		}
		pages = append(pages, Page{start, size})
	}
	if len(pages) == 0 {
		return nil, errors.New("empty DCX directory")
	}
	return pages, nil
}
