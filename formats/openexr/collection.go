package openexr

import (
	"encoding/binary"

	"github.com/rabenauge/picsetgo"
	exrmeta "github.com/rabenauge/picsetgo/metadata/openexr"
)

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	if len(data) < 8 || binary.LittleEndian.Uint32(data[4:])&0x1000 == 0 {
		return nil, nil
	}
	parts, err := exrmeta.Parts(data)
	if err != nil {
		return nil, err
	}
	entries := make([]picsetgo.CollectionEntry, len(parts))
	for i, p := range parts {
		entries[i] = picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPart, Name: p.Name, Width: p.Width, Height: p.Height, SourceIndex: i}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			b, err := p.SinglePart()
			if err != nil {
				return nil, err
			}
			return d.DecodeLimited(b, l)
		}}
	}
	return entries, nil
}
