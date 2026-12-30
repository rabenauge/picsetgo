package openexr

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

func (h *header) document(m *metadata.Metadata, p partHeader) {
	d := &metadata.DocumentMetadata{PageNames: make([]string, len(h.parts))}
	m.Document = d
	for i, part := range h.parts {
		if utf8.ValidString(part.name) && !strings.ContainsRune(part.name, 0) {
			d.PageNames[i] = part.name
		}
	}
	if dpi := m.Technical.DPI; dpi != nil {
		d.XResolution, d.YResolution = dpi.X, dpi.Y
	}
	for _, a := range p.attrs {
		if a.name == "displayWindow" {
			w, h := dimensions(a.value)
			if w <= math.MaxInt && h <= math.MaxInt {
				d.Width, d.Height = int(w), int(h)
			}
		}
		if a.kind == "preview" {
			if preview, ok := a.preview(); ok {
				m.Previews = append(m.Previews, preview)
			} else {
				m.Warnings = append(m.Warnings, fmt.Sprintf("OpenEXR: invalid preview attribute %q", a.name))
			}
		}
	}
	d.HasThumbnail = new(len(m.Previews) > 0)
	if p.tiled {
		// Unit tiles yield pixel dimensions with the file's level rounding.
		levels := p.tileLayout(1, 1)
		for x, y := range levels.levelPairs() {
			if x == 0 && y == 0 {
				continue
			}
			m.Previews = append(m.Previews, metadata.PreviewInfo{
				Type: metadata.PreviewMipmap, Format: "openexr", Source: fmt.Sprintf("tiles[%d,%d]", x, y),
				Width: int(levels.xTiles[x]), Height: int(levels.yTiles[y]),
			})
		}
	}
}

func (a attribute) preview() (metadata.PreviewInfo, bool) {
	if len(a.value) < 8 || (len(a.value)-8)%4 != 0 {
		return metadata.PreviewInfo{}, false
	}
	w, h := uint64(little.Uint32(a.value)), uint64(little.Uint32(a.value[4:]))
	size := len(a.value) - 8
	if w == 0 || h == 0 || w*h != uint64(size/4) {
		return metadata.PreviewInfo{}, false
	}
	return metadata.PreviewInfo{
		Type: metadata.PreviewImage, Format: "rgba8", Source: a.name,
		Width: int(w), Height: int(h), Offset: new(int64(a.end - size)), Size: int64(size),
	}, true
}
