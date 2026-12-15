// Package tiff inspects and edits TIFF and BigTIFF under the registry key
// "tiff". [Adapter] reads image properties, descriptive fields, camera and
// GPS tags and rights information for one page. Page zero is the default.
//
// Ordinary edits can append a replacement image directory while preserving
// strips, tiles, other pages and private data at their original offsets.
// Old metadata bytes can remain in the file. Use [Adapter.Sanitize] for
// privacy cleanup across all pages.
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

// Adapter operates on one zero-based main-chain page. Reads prefer XMP
// when XMP and native tags describe the same field. Edits update existing
// copies. NewFieldStandard defaults to "XMP". Set it to "TIFF" for fields
// with native tags. Native text has narrower character and value limits.
type Adapter struct {
	Page             int
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "tiff", SupportedStandards: []string{"TIFF", "EXIF", "XMP", "IPTC", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}.Describe()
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
	if err == nil {
		photo := packet.PhotoDirectory{Data: d.data, Order: d.order, Big: d.big}
		for _, e := range d.pages[a.Page].entries {
			photo.Entries = append(photo.Entries, e.raw)
		}
		m.photo = photo
		m.capture = photo.Read()
		for f, v := range m.capture {
			if len(m.fields[f]) == 0 && len(v) > 0 {
				m.fields[f] = v
			}
		}
	}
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
	tech := d.technical(page)
	return (&metadata.Metadata{HDR: d.samples(page, tech), Color: d.color(page), Technical: tech, Format: "tiff", Variant: variant, Width: page.width, Height: page.height,
		PageIndex: &a.Page, PageCount: len(d.pages), Fields: m.fields, FieldSources: m.origins(), Native: m.native, Warnings: m.warnings}).WithDetails(), nil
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
	var native, other metadata.Patch
	for _, c := range p {
		if packet.PhotoDirectoryField(c.Field) {
			x := m.sources[xmpTag]
			if x != nil && (x.opaque || x.duplicate) {
				return fmt.Errorf("%w: ambiguous TIFF XMP", metadata.ErrUnsupported)
			}
			inXMP := false
			if x != nil {
				_, inXMP = x.fields[c.Field]
			}
			if _, present := m.capture[c.Field]; present || !inXMP && standard == "TIFF" {
				native = append(native, c)
				if !inXMP {
					continue
				}
			}
		}
		other = append(other, c)
	}
	changes, err := m.changes(ctx, other, standard)
	if err != nil {
		return err
	}
	if len(native) > 0 {
		d.photoRows, d.photoTail, err = m.photo.Edit(native, maxMetadata)
		if err != nil {
			return err
		}
	}
	return d.rewrite(ctx, dst, a.Page, changes)
}

func (a Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	d, m, err := a.open(ctx, src)
	if err != nil {
		return err
	}
	if profile != nil {
		if err := metadata.ValidateICCProfile(profile, d.technical(&d.pages[a.Page]).ColorModel); err != nil {
			return err
		}
	}
	found := false
	for _, block := range m.native {
		if block.Standard == "ICC" {
			if found {
				return fmt.Errorf("%w: repeated ICC profile", metadata.ErrUnsupported)
			}
			found = true
			m.size -= len(block.Data)
		}
	}
	if !found && profile == nil {
		return streamio.Write(ctx, dst, d.data)
	}
	if m.size+len(profile) > maxMetadata {
		return fmt.Errorf("%w: metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}

	var value *replacement
	if profile != nil {
		value = &replacement{7, uint64(len(profile)), profile}
	}
	return d.rewrite(ctx, dst, a.Page, map[uint16]*replacement{34675: value})
}
