package heif

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/hdr"
)

func (d *container) readProperties(ctx context.Context, m *metadata.Metadata, limit int) error {
	return d.inspectProperties(ctx, m, limit, nil)
}

func (d *container) inspectProperties(ctx context.Context, m *metadata.Metadata, limit int, edit *profileEdit) error {
	if m.Technical == nil {
		m.Technical = &metadata.TechnicalMetadata{}
	}
	if len(d.auxiliary) == 0 {
		m.Technical.HasAlpha = new(false)
	}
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
	if edit != nil {
		edit.children = children
		edit.properties = properties
		edit.refs = make([]int, len(properties)+1)
	}
	hasLight := false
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
			if edit != nil && id == d.primary {
				if edit.ipma.raw != nil {
					return unsupported("multiple primary ipma entries")
				}
				edit.ipma = child
				edit.countOffset = len(child.payload) - len(r.data) - 1
				edit.width = assocWidth
			}
			for range n {
				association := r.uint(assocWidth)
				index := int(association & indexMask)
				if index > len(properties) {
					return fmt.Errorf("%w: ipma property index", errMalformed)
				}
				if edit != nil {
					edit.refs[index]++
					if id == d.primary {
						if index > 0 && isProfile(properties[index-1]) {
							if edit.old != 0 {
								return unsupported("multiple primary ICC associations")
							}
							edit.old = index
							edit.essential = association &^ indexMask
						} else {
							edit.keep = appendUint(edit.keep, assocWidth, association)
						}
					}
				}
				if d.auxiliary[id] && index > 0 {
					prop := properties[index-1]
					if prop.kind == "auxC" && len(prop.payload) > 4 {
						urn, _, _ := bytes.Cut(prop.payload[4:], []byte{0})
						switch string(urn) {
						case "urn:mpeg:mpegB:cicp:systems:auxiliary:alpha", "urn:mpeg:hevc:2015:auxid:1":
							m.Technical.HasAlpha = new(true)
							m.Technical.AlphaMode = "Straight"
							if d.premultiplied[id] {
								m.Technical.AlphaMode = "Premultiplied"
							}
						}
					}
				}
				if id != d.primary || index == 0 || seen[index] {
					continue
				}
				seen[index] = true
				b := properties[index-1]
				switch b.kind {
				case "pixi":
					if len(b.payload) >= 5 && b.payload[0] == 0 && int(b.payload[4]) == len(b.payload)-5 {
						depths := make([]int, int(b.payload[4]))
						for i := range depths {
							depths[i] = int(b.payload[5+i])
						}
						m.Technical.SetChannelDepths(depths...)
					}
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
				case "mdcv", "clli":
					if m.HDR == nil {
						m.HDR = &metadata.HDRMetadata{}
					}
					if b.kind == "clli" {
						if hasLight {
							return fmt.Errorf("%w: duplicate clli", errMalformed)
						}
						hasLight = true
					}
					if err := hdr.Read(m.HDR, b.kind, b.payload); err != nil {
						return fmt.Errorf("%w: %v", errMalformed, err)
					}
				case "colr":
					if len(b.payload) < 4 {
						return fmt.Errorf("%w: truncated colr property", errMalformed)
					}
					kind := string(b.payload[:4])
					if kind == "nclx" {
						v := b.payload[4:]
						if len(v) != 7 {
							return fmt.Errorf("%w: invalid nclx property", errMalformed)
						}
						m.Color = &metadata.ColorMetadata{}
						m.Color.SetCICP(metadata.CICP{Primaries: be.Uint16(v), Transfer: be.Uint16(v[2:]), Matrix: be.Uint16(v[4:]), FullRange: v[6]&128 != 0})
					}
					if !isProfile(b) {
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
	if edit != nil {
		edit.total = totalAssociations
	}
	return nil
}
