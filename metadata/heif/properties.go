package heif

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
)

func (d *container) readProperties(ctx context.Context, m *metadata.Metadata, limit int) error {
	iprp := d.tables["iprp"]
	if iprp.raw == nil {
		return nil
	}
	children, err := boxes(ctx, iprp.payload)
	if err != nil {
		return err
	}
	var properties []box
	var foundProperties bool
	for _, child := range children {
		if child.kind != "ipco" {
			continue
		}
		if foundProperties {
			return fmt.Errorf("%w: duplicate ipco", errMalformed)
		}
		foundProperties = true
		properties, err = boxes(ctx, child.payload)
		if err != nil {
			return err
		}
	}
	seen := make(map[int]bool)
	totalEntries, totalAssociations := uint64(0), 0
	for _, child := range children {
		if child.kind != "ipma" {
			continue
		}
		r, err := fullBox(child, 1)
		if err != nil {
			return err
		}
		idWidth := 2 + 2*int(child.payload[0])
		assocWidth := 1 + int(child.payload[3]&1)
		indexMask := uint64(0x7f)
		if assocWidth == 2 {
			indexMask = 0x7fff
		}
		count := r.uint(4)
		totalEntries += count
		if count > maxItems || totalEntries > maxExtents {
			return unsupported("too many ipma items")
		}
		for range count {
			if err := ctx.Err(); err != nil {
				return err
			}
			id, n := uint32(r.uint(idWidth)), int(r.uint(1))
			totalAssociations += n
			if totalAssociations > maxExtents {
				return unsupported("too many item property associations")
			}
			if r.bad || id == 0 || n*assocWidth > len(r.data) {
				return fmt.Errorf("%w: truncated ipma associations", errMalformed)
			}
			d.reserved[id] = true
			for range n {
				index := int(r.uint(assocWidth) & indexMask)
				if index > len(properties) {
					return fmt.Errorf("%w: ipma property index", errMalformed)
				}
				if id != d.primary || index == 0 || seen[index] {
					continue
				}
				seen[index] = true
				b := properties[index-1]
				switch b.kind {
				case "ispe":
					p, err := fullBox(b, 0)
					if err != nil {
						return err
					}
					w, h := p.uint(4), p.uint(4)
					if p.bad || min(w, h) == 0 || max(w, h) > math.MaxInt32 {
						return fmt.Errorf("%w: ispe dimensions", errMalformed)
					}
					if m.Width == 0 {
						m.Width, m.Height = int(w), int(h)
					}
				case "colr":
					if len(b.payload) < 4 {
						return fmt.Errorf("%w: truncated colr property", errMalformed)
					}
					kind := string(b.payload[:4])
					if kind != "prof" && kind != "rICC" {
						continue
					}
					profile := b.payload[4:]
					if len(profile) > limit {
						return unsupported("metadata exceeds 16 MiB")
					}
					limit -= len(profile)
					m.Native = append(m.Native, metadata.NativeBlock{
						Standard: "ICC", Name: kind, Source: "ipco/colr", Data: bytes.Clone(profile),
					})
				}
			}
		}
		if r.bad || len(r.data) != 0 {
			return fmt.Errorf("%w: ipma table size", errMalformed)
		}
	}
	return nil
}
