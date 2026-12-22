// Package dcx reads PCX headers and edits per-page resolution in DCX files.
package dcx

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pcxfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/pcxinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

var ErrPageOutOfRange = errors.New("dcx: page out of range")

// Adapter selects a zero-based PCX page. The default is the first page.
type Adapter struct{ Page int }

func (a Adapter) ForEntry(index int) metadata.CapabilityProvider {
	a.Page = index
	return a
}

func (Adapter) Capabilities() metadata.Capabilities {
	field := metadata.FieldCapabilities{Read: true, Set: true, Remove: true}
	axis := metadata.FieldConstraints{Type: "integer", Unit: "pixels per inch", Syntax: "1..65535"}
	return metadata.Capabilities{
		Format: "dcx", SupportedStandards: []string{"PCX"}, CanRead: true,
		CanRewriteLosslessly: true, SupportsRawMetadata: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.XResolution: field, metadata.YResolution: field, metadata.ResolutionUnit: field,
		},
		FieldConstraints: map[metadata.Field]metadata.FieldConstraints{
			metadata.XResolution: axis, metadata.YResolution: axis,
			metadata.ResolutionUnit: {Type: "integer", AllowedValues: []string{"2"}, Syntax: "inches, implicit when either axis is present"},
		},
	}.Describe()
}

type document struct {
	source *io.SectionReader
	offset int64
	count  int
	raw    []byte
	header pcxfile.Header
}

func (a Adapter) open(ctx context.Context, src io.Reader) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	section, err := imagelimit.SeekableSection(src)
	if err != nil {
		return nil, err
	}
	if section == nil {
		b, err := streamio.ReadAll(ctx, src)
		if err != nil {
			return nil, err
		}
		section = io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b)))
	}
	// The first offset bounds compact directories. Avoid reading pixels
	// even when the file is shorter than a padded directory.
	var prefix [pcxfile.DirectorySize]byte
	if _, err := section.ReadAt(prefix[:8], 0); err != nil {
		return nil, err
	}
	n := min(binary.LittleEndian.Uint32(prefix[4:]), uint32(len(prefix)))
	if n > 8 {
		if _, err := section.ReadAt(prefix[8:n], 8); err != nil {
			return nil, err
		}
	}
	pages, err := pcxfile.Directory(prefix[:max(8, n)], int(section.Size()))
	if err != nil {
		return nil, err
	}
	if a.Page < 0 || a.Page >= len(pages) {
		return nil, fmt.Errorf("%w: %d for %d pages", ErrPageOutOfRange, a.Page, len(pages))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := &document{source: section, offset: int64(pages[a.Page].Start), count: len(pages), raw: make([]byte, pcxfile.HeaderSize)}
	if _, err := section.ReadAt(d.raw, d.offset); err != nil {
		return nil, err
	}
	d.header, err = pcxfile.Parse(d.raw)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, err := a.open(ctx, src)
	if err != nil {
		return nil, err
	}
	h := d.header
	m := &metadata.Metadata{
		Format: "dcx", Variant: "PCX", Width: h.Width(), Height: h.Height(),
		PageIndex: &a.Page, PageCount: d.count,
		Native: []metadata.NativeBlock{{Standard: "PCX", Name: "Header", Data: d.raw}},
	}
	pcxinfo.Fill(m, int(h.Version), int(h.BitsPerPixel), int(h.Planes), int(h.XResolution), int(h.YResolution))
	m.Technical.FileSize = d.source.Size()
	m.FieldSources.RecordBlock(0, m.Native[0], m.Fields)
	return m.WithDetails(), nil
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if a.Page < 0 {
		return ErrPageOutOfRange
	}
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	for _, c := range p {
		if c.Op == metadata.Remove {
			continue
		}
		if c.Field == metadata.ResolutionUnit {
			if c.Values[0] != "2" {
				return fmt.Errorf("%w: PCX resolution is in inches", metadata.ErrInvalidPatch)
			}
			continue
		}
		v, ok := metadata.Number(c.Values[0])
		if !ok || v < 1 || v > 65535 || v != float64(uint16(v)) {
			return fmt.Errorf("%w: PCX resolution requires an integer from 1 to 65535", metadata.ErrInvalidPatch)
		}
	}
	return nil
}

// Rewrite changes only the two unsigned resolution words of the selected page.
func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	if dst == nil {
		return errors.New("dcx: missing output stream")
	}
	d, err := a.open(ctx, src)
	if err != nil {
		return err
	}
	raw := d.raw
	var unit metadata.Operation
	for _, c := range p {
		if c.Field == metadata.ResolutionUnit {
			unit = c.Op
			continue
		}
		offset := 12
		if c.Field == metadata.YResolution {
			offset = 14
		}
		var v float64
		if c.Op == metadata.Set {
			v, _ = metadata.Number(c.Values[0])
		}
		binary.LittleEndian.PutUint16(raw[offset:], uint16(v))
	}
	// The PCX header has no separate unit tag.
	if unit != "" && (unit == metadata.Set) != (binary.LittleEndian.Uint32(raw[12:]) != 0) {
		return fmt.Errorf("%w: PCX resolution unit requires a resolution", metadata.ErrInvalidPatch)
	}
	// Stream unchanged ranges directly from seekable inputs.
	end := d.offset + pcxfile.HeaderSize
	out := io.MultiReader(io.LimitReader(d.source, d.offset), bytes.NewReader(raw),
		io.NewSectionReader(d.source, end, d.source.Size()-end))
	_, err = io.CopyN(dst, streamio.WithContext(ctx, out), d.source.Size())
	return err
}
