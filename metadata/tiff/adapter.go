// Package tiff reads and rewrites descriptive metadata on a selected TIFF or
// BigTIFF page. Pixel strips, tiles, other pages and private data retain
// their original storage. Register Adapter{} under "tiff" for the first page.
package tiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const maxMetadata = 16 << 20 // Aggregate recognized tag payloads on one page.

// ErrPageOutOfRange identifies a page outside the main image directory chain.
var ErrPageOutOfRange = errors.New("tiff: page out of range")

// Adapter operates on one zero-based main-chain page. Reads prefer XMP over
// native TIFF text when both describe the same field. Changes update both
// copies. NewFieldStandard selects "XMP" (the default) or "TIFF" for new
// fields. Native TIFF text tags have narrower character and value limits.
type Adapter struct {
	Page             int
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "tiff", CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if a.Page < 0 {
		return fmt.Errorf("%w: %d", ErrPageOutOfRange, a.Page)
	}
	switch a.NewFieldStandard {
	case "", "XMP", "TIFF":
	default:
		return fmt.Errorf("%w: TIFF metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, 16<<10, maxMetadata)
}

func (a Adapter) open(ctx context.Context, src io.Reader) (*document, *pageMetadata, error) {
	if a.Page < 0 {
		return nil, nil, fmt.Errorf("%w: %d", ErrPageOutOfRange, a.Page)
	}
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	d, err := parseDocument(ctx, b)
	if err != nil {
		return nil, nil, err
	}
	if a.Page >= len(d.pages) {
		return nil, nil, fmt.Errorf("%w: index %d for %d pages", ErrPageOutOfRange, a.Page, len(d.pages))
	}
	m, err := readFields(ctx, d.pages[a.Page])
	return d, m, err
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, m, err := a.open(ctx, src)
	if err != nil {
		return nil, err
	}
	variant := "TIFF"
	if d.big {
		variant = "BigTIFF"
	}
	for i := range m.native {
		// Avoid keeping an entire TIFF alive for a few bytes of native data.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.native[i].Data = bytes.Clone(m.native[i].Data)
	}
	page := &d.pages[a.Page]
	return &metadata.Metadata{Format: "tiff", Variant: variant, Width: page.width, Height: page.height,
		PageIndex: &a.Page, PageCount: len(d.pages), Fields: m.fields, Native: m.native, Warnings: m.warnings}, nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	d, m, err := a.open(ctx, src)
	if err != nil {
		return err
	}
	standard := a.NewFieldStandard
	if standard == "" {
		standard = "XMP"
	}
	changes, err := m.changes(ctx, p, standard)
	if err != nil {
		return err
	}
	return d.rewrite(ctx, dst, a.Page, changes)
}
