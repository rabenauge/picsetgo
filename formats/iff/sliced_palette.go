package iff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
)

// Some writers keep older scanline tables alongside their PCHG replacement.
// Preserve them all for native export; use the most expressive one for display.
type scanlineChunks []planar.Chunk

func (chunks *scanlineChunks) add(id string, data []byte) error {
	for _, c := range *chunks {
		if c.ID == id {
			return fmt.Errorf("multiple IFF %s chunks", id)
		}
	}
	*chunks = append(*chunks, planar.Chunk{ID: id, Data: data})
	return nil
}

func (chunks scanlineChunks) decode(height int) (*paletteChanges, error) {
	for _, id := range []string{"PCHG", "CTBL", "SHAM"} {
		for _, c := range chunks {
			if c.ID != id {
				continue
			}
			if id == "PCHG" {
				return parsePCHG(c.Data)
			}
			return parseScanlineTable(c, height)
		}
	}
	return nil, nil
}

// CTBL stores sixteen RGB444 registers per raster line. SHAM version zero
// prefixes the table with a version word and reserves register zero for black.
func parseScanlineTable(chunk planar.Chunk, height int) (*paletteChanges, error) {
	data := chunk.Data
	sham := chunk.ID == "SHAM"
	if sham {
		if len(data) < 2 {
			return nil, errors.New("truncated SHAM version")
		}
		if version := binary.BigEndian.Uint16(data); version != 0 {
			return nil, fmt.Errorf("unsupported SHAM version %d", version)
		}
		data = data[2:]
	}
	const rowBytes = 16 * 2
	if len(data) == 0 || len(data)%rowBytes != 0 {
		return nil, fmt.Errorf("%s requires complete 16-color palette rows", chunk.ID)
	}
	rows := min(height, len(data)/rowBytes)
	lines := make([]paletteChangeLine, rows)
	entries := make([]registerChange, 16*rows)
	for y := range rows {
		pal := entries[16*y:][:16]
		for i := range pal {
			rgb := binary.BigEndian.Uint16(data)
			data = data[2:]
			if sham && i == 0 {
				rgb = 0
			}
			pal[i] = registerChange{register: uint16(i), color: rgb444(rgb)}
		}
		lines[y] = paletteChangeLine{line: y, changes: pal}
	}
	return &paletteChanges{lines: lines, slicedHAM: sham}, nil
}

func rgb444(word uint16) color.NRGBA {
	return color.NRGBA{R: byte(word>>8&15) * 17, G: byte(word>>4&15) * 17, B: byte(word&15) * 17, A: 255}
}
