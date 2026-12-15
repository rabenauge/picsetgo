// Package psd reads and edits document-level Photoshop image resources.
// Register Adapter{} under "psd" for both PSD and PSB files.
package psd

import (
	"bytes"
	"context"
	"crypto/md5" // Photoshop's IPTC digest resource is defined as MD5.
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	iptcID      = 1028
	iccID       = 1039
	xmpID       = 1060
	digestID    = 1061
	maxMetadata = 16 << 20 // Aggregate recognized image resource payloads.
)

var resourceNames = map[uint16]struct{ standard, name string }{
	iptcID:   {"IPTC", "IPTC-NAA"},
	iccID:    {"ICC", "ICCProfile"},
	xmpID:    {"XMP", "XMP"},
	digestID: {"Photoshop", "IPTCDigest"},
}

// Adapter reads XMP first and updates all existing XMP and IPTC copies of
// an edited field. NewFieldStandard selects "XMP" (the default) or "IPTC".
type Adapter struct{ NewFieldStandard string }

func (Adapter) Capabilities() metadata.Capabilities {
	fields := packet.XMPFields()
	fields[metadata.Copyright] = metadata.FieldCapabilities{Read: true}
	fields[metadata.Software] = metadata.FieldCapabilities{Read: true}
	return metadata.Capabilities{Format: "psd", CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: fields}
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	switch a.NewFieldStandard {
	case "", "XMP", "IPTC":
	default:
		return fmt.Errorf("%w: PSD metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, 16<<10, maxMetadata)
}

type source struct {
	data              []byte
	fields            metadata.Fields
	duplicate, opaque bool
}

type resourceMetadata struct {
	sources  map[uint16]*source
	fields   metadata.Fields
	warnings []string
	size     int
}

func open(ctx context.Context, src io.Reader) (*document, *resourceMetadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	m := &resourceMetadata{sources: make(map[uint16]*source), fields: metadata.Fields{}}
	for _, r := range d.resources {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		name, ok := resourceNames[r.id]
		if !ok || r.sig != "8BIM" {
			continue
		}
		if len(r.data) > maxMetadata-m.size {
			return nil, nil, fmt.Errorf("%w: PSD metadata exceeds 16 MiB", metadata.ErrUnsupported)
		}
		m.size += len(r.data)
		if r.id == iccID {
			continue
		}
		if first := m.sources[r.id]; first != nil {
			if !first.duplicate {
				m.warnings = append(m.warnings, fmt.Sprintf("PSD: repeated %s resource, using the first", name.name))
			}
			first.duplicate = true
			continue
		}
		s := &source{data: r.data}
		m.sources[r.id] = s
		var parseErr error
		switch r.id {
		case iptcID:
			s.fields, parseErr = packet.ParseIIM(r.data, maxMetadata)
		case xmpID:
			if packet.WideXMP(r.data) {
				parseErr = fmt.Errorf("%w: UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
			} else {
				s.fields, parseErr = packet.ParseXMP(r.data, maxMetadata)
			}
		}
		if parseErr != nil {
			if !errors.Is(parseErr, metadata.ErrUnsupported) {
				return nil, nil, fmt.Errorf("PSD %s: %w", name.name, parseErr)
			}
			s.opaque = true
			m.warnings = append(m.warnings, parseErr.Error())
		}
	}
	for _, id := range []uint16{xmpID, iptcID} {
		if s := m.sources[id]; s != nil {
			for f := range packet.XMPFieldOrder() {
				if values := s.fields[f]; len(values) > 0 {
					if prior, ok := m.fields[f]; !ok {
						m.fields[f] = values
					} else if !slices.Equal(prior, values) {
						m.warnings = append(m.warnings, fmt.Sprintf("PSD: conflicting %s in XMP and IPTC, using XMP", f))
					}
				}
			}
		}
	}
	return d, m, ctx.Err()
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, m, err := open(ctx, src)
	if err != nil {
		return nil, err
	}
	result := &metadata.Metadata{Format: "psd", Variant: d.variant, Width: d.width, Height: d.height, Fields: m.fields, Warnings: m.warnings}
	for _, r := range d.resources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if name, ok := resourceNames[r.id]; ok && r.sig == "8BIM" {
			result.Native = append(result.Native, metadata.NativeBlock{Standard: name.standard, Name: name.name, Data: bytes.Clone(r.data)})
		}
	}
	return result, nil
}

// Apply the patch to the visible fields first. Appending a keyword to a
// conflicting pair therefore gives both standards the same final values.
func (a Adapter) edits(ctx context.Context, m *resourceMetadata, p metadata.Patch) (map[uint16][]byte, error) {
	final, err := a.Capabilities().Apply(m.fields, p)
	if err != nil {
		return nil, err
	}
	touched := make(map[metadata.Field]bool)
	for _, c := range p {
		touched[c.Field] = true
	}
	pending := make(map[uint16]metadata.Patch)
	for f := range packet.XMPFieldOrder() {
		if !touched[f] {
			continue
		}
		change := metadata.Change{Field: f, Op: metadata.Remove}
		if values, ok := final[f]; ok {
			change.Op, change.Values = metadata.Set, values
		}
		found := false
		for _, id := range []uint16{xmpID, iptcID} {
			s := m.sources[id]
			if s == nil || (id == iptcID && !packet.SupportsIIMField(f)) {
				continue
			}
			if s.duplicate || s.opaque {
				return nil, fmt.Errorf("%w: ambiguous or unsupported PSD %s for %s", metadata.ErrUnsupported, resourceNames[id].name, f)
			}
			if _, exists := s.fields[f]; exists {
				pending[id] = append(pending[id], change)
				found = true
			}
		}
		if !found && change.Op != metadata.Remove {
			id := uint16(xmpID)
			if a.NewFieldStandard == "IPTC" {
				id = iptcID
			}
			pending[id] = append(pending[id], change)
		}
	}
	out := make(map[uint16][]byte)
	for _, id := range []uint16{xmpID, iptcID} {
		patch := pending[id]
		if len(patch) == 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var original, next []byte
		if s := m.sources[id]; s != nil {
			original = s.data
		}
		if id == xmpID {
			next, err = packet.RewriteXMP(original, patch, maxMetadata)
		} else {
			next, err = packet.RewriteIIM(original, patch, maxMetadata)
		}
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(original, next) {
			out[id] = next
		}
	}
	if next, ok := out[iptcID]; ok {
		if err := m.updateDigests(out, next); err != nil {
			return nil, err
		}
	}
	size := m.size
	for id, next := range out {
		size += len(next)
		if s := m.sources[id]; s != nil {
			size -= len(s.data)
		}
	}
	if size > maxMetadata {
		return nil, fmt.Errorf("%w: rewritten PSD metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}
	return out, ctx.Err()
}

func (m *resourceMetadata) updateDigests(out map[uint16][]byte, next []byte) error {
	var old []byte
	if s := m.sources[iptcID]; s != nil {
		old = s.data
	}
	if s := m.sources[digestID]; s != nil {
		before := md5.Sum(old)
		if s.duplicate || !bytes.Equal(s.data, before[:]) {
			return fmt.Errorf("%w: PSD IPTC digest is ambiguous or stale", metadata.ErrUnsupported)
		}
		after := md5.Sum(next)
		out[digestID] = after[:]
	}
	if s := m.sources[xmpID]; s != nil {
		xmp := s.data
		if edited, ok := out[xmpID]; ok {
			xmp = edited
		}
		updated, err := packet.UpdateLegacyIPTCDigest(xmp, old, next, maxMetadata)
		if err != nil {
			return err
		}
		if !bytes.Equal(xmp, updated) {
			out[xmpID] = updated
		}
	}
	return nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	d, m, err := open(ctx, src)
	if err != nil {
		return err
	}
	changes, err := a.edits(ctx, m, p)
	if err != nil {
		return err
	}
	return d.rewrite(ctx, dst, changes)
}
