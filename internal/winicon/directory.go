package winicon

import (
	"errors"
	"image"
)

// Entry describes one directory record. Data borrows the original bytes.
// Err marks invalid records so collection indices remain stable.
type Entry struct {
	Offset, Width, Height int
	Depth                 uint16
	Hotspot               image.Point
	Data                  []byte
	Err                   error
}

// Directory checks image ranges and cursor hotspots without reading pixels.
func Directory(data []byte) ([]Entry, error) {
	format, count := Format(data), directoryCount(data)
	if format == "" || count == 0 {
		return nil, errors.New("invalid icon directory")
	}
	entries := make([]Entry, count)
	for i := range entries {
		e, err := readEntry(data, count, i, format)
		entries[i] = Entry{Offset: e.offset, Width: e.width, Height: e.height, Depth: e.depth, Hotspot: e.hotspot, Data: e.data, Err: err}
	}
	return entries, nil
}
