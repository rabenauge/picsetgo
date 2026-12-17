package iff

import (
	"context"
	"fmt"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/iffdata"
)

type paletteChanges = iffdata.PaletteChanges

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
				return iffdata.ParsePCHG(context.Background(), c.Data)
			}
			return iffdata.ParseScanlineTable(c.ID, c.Data, height)
		}
	}
	return nil, nil
}
