// Package ico inspects Windows icon and cursor directories without decoding pixels.
package ico

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/winicon"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dibinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/iconinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter defaults to the largest supported header. A non-nil Entry selects
// a zero-based directory record without fallback. Cursor selects CUR files.
type Adapter struct {
	Cursor bool
	Entry  *int
}

func (a Adapter) ForEntry(index int) metadata.CapabilityProvider {
	a.Entry = &index
	return a
}

func (a Adapter) format() string {
	if a.Cursor {
		return "cur"
	}
	return "ico"
}

func (a Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: a.format(), CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"ICONDIR", "DIB", "PNG"}, Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.PixelsPerMeter: {Read: true}}}.Describe()
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	format := a.format()
	if winicon.Format(b) != format {
		return nil, fmt.Errorf("expected %s directory", format)
	}
	entries, err := winicon.Directory(b)
	if err != nil {
		return nil, err
	}
	if a.Entry != nil && (*a.Entry < 0 || *a.Entry >= len(entries)) {
		return nil, fmt.Errorf("%w: %s entry %d", metadata.ErrUnsupported, format, *a.Entry)
	}
	var selected *metadata.Metadata
	var previews []metadata.PreviewInfo
	var firstErr error
	// Overlapping directory ranges are legal. Bound cumulative header reads
	// even when entries alias the same large PNG metadata.
	budget := imagelimit.MaxBytes
	for i, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e.Err != nil {
			if a.Entry != nil && i == *a.Entry {
				return nil, e.Err
			}
			if firstErr == nil {
				firstErr = e.Err
			}
			continue
		}
		kind := "dib"
		if bytes.HasPrefix(e.Data, []byte("\x89PNG\r\n\x1a\n")) {
			kind = "png"
		}
		previews = append(previews, metadata.PreviewInfo{
			Type: metadata.PreviewIcon, Format: kind, Source: fmt.Sprintf("%s[%d]", format, i), Width: e.Width, Height: e.Height, Offset: new(int64(e.Offset)), Size: int64(len(e.Data)),
		})
		if a.Entry != nil && *a.Entry != i {
			continue
		}
		if selected != nil {
			area, prev := e.Width*e.Height, selected.Width*selected.Height
			if area < prev || area == prev && e.Depth <= entries[*selected.PageIndex].Depth {
				continue
			}
		}
		m := &metadata.Metadata{Format: format, PageIndex: new(i), PageCount: len(entries), Width: e.Width, Height: e.Height}
		if kind == "png" {
			var w, h int
			m.Technical, w, h, err = iconinfo.PNG(e.Data[:min(len(e.Data), budget)])
			budget -= min(len(e.Data), budget)
			if err == nil && (w != e.Width || h != e.Height) {
				err = fmt.Errorf("PNG dimensions differ from %s directory", format)
			}
			m.Variant = "PNG"
		} else {
			var info dib.Info
			info, err = dib.Inspect(bytes.NewReader(e.Data), dib.Options{IconSize: image.Pt(e.Width, e.Height)})
			if err == nil {
				dibinfo.Fill(m, info)
				if info.Depth != 32 {
					m.Technical.HasAlpha, m.Technical.AlphaMode = new(true), "AND mask"
				}
			}
		}
		if err != nil {
			if a.Entry != nil {
				return nil, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		selected = m
	}
	if selected == nil {
		return nil, fmt.Errorf("%s: no supported image header: %w", format, firstErr)
	}
	if firstErr != nil {
		selected.Warnings = append(selected.Warnings, firstErr.Error())
	}
	selected.Previews = previews
	selected.Native = append(selected.Native, metadata.NativeBlock{Standard: "ICONDIR", Name: "Directory", Data: bytes.Clone(b[:6+16*len(entries)])})
	t := selected.Technical
	t.FileSize, t.ByteOrder, t.MIMEType = int64(len(b)), "little", "image/vnd.microsoft.icon"
	if a.Cursor {
		t.MIMEType = "image/x-win-bitmap"
		p := entries[*selected.PageIndex].Hotspot
		selected.Retro = &metadata.RetroMetadata{Platform: "Windows", Hotspot: &metadata.FrameOffset{X: p.X, Y: p.Y}}
	}
	return selected.WithDetails(), ctx.Err()
}
