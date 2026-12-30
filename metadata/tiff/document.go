package tiff

import (
	"context"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func (d *document) inspectDocument(ctx context.Context, m *metadata.Metadata, selected *directory) {
	doc := &metadata.DocumentMetadata{Width: selected.width, Height: selected.height, PageNames: make([]string, len(d.pages))}
	m.Document = doc
	if dpi := m.Technical.DPI; dpi != nil {
		doc.XResolution, doc.YResolution = dpi.X, dpi.Y
	}
	// Multiple directories can refer to the same large text payload. Charge
	// each reference before inspecting or copying the name.
	remaining := maxMetadata
	for i, page := range d.pages {
		if ctx.Err() != nil {
			return
		}
		for _, e := range page.entries {
			if e.tag != 285 || remaining < 0 {
				continue
			}
			if len(e.data) > remaining {
				m.Warnings = append(m.Warnings, "TIFF: page names exceed size limit")
				remaining = -1
			} else {
				remaining -= len(e.data)
				if names, err := packet.ParseTIFFText("PageName", e.typ, e.data); err == nil {
					doc.PageNames[i] = names[0]
				}
			}
			break
		}
		if preview, ok := d.reducedImage(page); ok {
			preview.Source = fmt.Sprintf("IFD%d", i)
			m.Previews = append(m.Previews, preview)
		}
	}
	d.subImages(ctx, m, selected)
	doc.HasThumbnail = new(len(m.Previews) > 0)
}

// Inspect direct SubIFDs of the selected page. Main-chain pages have already
// been checked. Do not follow nested links or revisit shared directories.
func (d *document) subImages(ctx context.Context, m *metadata.Metadata, selected *directory) {
	var seen map[uint64]bool
	var warned bool
	entries, checks, refs := d.entryCount, maxRangeChecks, maxDirectories
	for _, e := range selected.entries {
		if e.tag != 330 {
			continue
		}
		if seen == nil {
			seen = make(map[uint64]bool, len(d.pages))
			for _, p := range d.pages {
				seen[p.offset] = true
			}
		}
		for i := range e.count {
			if ctx.Err() != nil {
				return
			}
			if refs == 0 || len(seen) >= maxDirectories {
				m.Warnings = append(m.Warnings, "TIFF: SubIFD preview limit exceeded")
				return
			}
			refs--
			off := d.unsignedAt(e, i)
			if off == 0 || seen[off] {
				continue
			}
			seen[off] = true
			p, err := d.readDirectory(ctx, off, &entries, &checks)
			if err != nil {
				if !warned {
					m.Warnings = append(m.Warnings, fmt.Sprintf("TIFF: skipping malformed SubIFDs, first at %d: %v", off, err))
					warned = true
				}
				continue
			}
			if preview, ok := d.reducedImage(p); ok {
				preview.Source = fmt.Sprintf("IFD%d.SubIFD%d", *m.PageIndex, i)
				m.Previews = append(m.Previews, preview)
			}
		}
	}
}

// A smaller page can be an unrelated image. Require an explicit
// reduced-resolution declaration and exclude transparency masks.
func (d *document) reducedImage(page directory) (metadata.PreviewInfo, bool) {
	var reduced, hasType bool
	var orientation, offset, size uint64
	for _, e := range page.entries {
		switch e.tag {
		case 254:
			reduced, hasType = d.scalar(e)&5 == 1, true
		case 255:
			if !hasType {
				reduced = d.scalar(e) == 2
			}
		case 274:
			orientation = d.scalar(e)
		case 513:
			offset = d.scalar(e)
		case 514:
			size = d.scalar(e)
		}
	}
	if !reduced || page.width == 0 || page.height == 0 {
		return metadata.PreviewInfo{}, false
	}
	p := metadata.PreviewInfo{Type: metadata.PreviewThumbnail, Format: "tiff", Width: page.width, Height: page.height}
	if orientation >= 1 && orientation <= 8 {
		p.Orientation = int(orientation)
	}
	if offset > 0 && size > 0 {
		p.Format, p.Offset, p.Size = "jpeg", new(int64(offset)), int64(size)
	}
	return p, true
}
