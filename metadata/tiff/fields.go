package tiff

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

const xmpTag uint16 = 700

var nativeTags = map[uint16]struct{ standard, name string }{
	269:    {"TIFF", "DocumentName"},
	270:    {"TIFF", "ImageDescription"},
	285:    {"TIFF", "PageName"},
	305:    {"TIFF", "Software"},
	315:    {"TIFF", "Artist"},
	33432:  {"TIFF", "Copyright"},
	xmpTag: {"XMP", "XMLPacket"},
	33723:  {"IPTC", "IPTC/NAA"},
	34377:  {"Photoshop", "PhotoshopImageResources"},
	34675:  {"ICC", "ICCProfile"},
}

type fieldSource struct {
	entry
	nativeIndex int
	fields      metadata.Fields
	duplicate   bool
	opaque      bool
	structural  bool // ImageDescription contains an image layout, not a caption.
}

type pageMetadata struct {
	photo    packet.PhotoDirectory
	capture  metadata.Fields
	fields   metadata.Fields
	native   []metadata.NativeBlock
	warnings []string

	sources  map[uint16]*fieldSource
	repeated []*fieldSource
	size     int // Includes opaque and repeated native payloads.
}

// Microscopy writers store image layout in ImageDescription. OME-TIFF
// permits UTF-8 XML in this ASCII tag, so inspect it before decoding text.
func structuralDescription(raw []byte) (bool, error) {
	raw = bytes.TrimRight(raw, "\x00")
	if version, ok := bytes.CutPrefix(raw, []byte("ImageJ=")); ok {
		line, rest, more := bytes.Cut(version, []byte("\n"))
		return more && len(bytes.TrimSpace(line)) > 0 && bytes.Contains(rest, []byte("=")), nil
	}
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if len(raw) == 0 || raw[0] != '<' {
		return false, nil
	}

	// Only the expanded name of the root is needed. Bound the prolog and
	// start tag before encoding/xml can allocate a large attribute slice.
	const maxHeader = 64 << 10
	r := bytes.NewReader(raw[:min(len(raw), maxHeader)])
	d := xml.NewDecoder(r)
	for {
		token, err := d.Token()
		if err != nil {
			if len(raw) > maxHeader && r.Len() == 0 && d.InputOffset() >= maxHeader {
				return false, fmt.Errorf("%w: TIFF ImageDescription XML header exceeds size limit", metadata.ErrUnsupported)
			}
			return false, nil // Ordinary captions can contain markup.
		}
		if root, ok := token.(xml.StartElement); ok {
			ns := root.Name.Space
			return root.Name.Local == "OME" && (strings.HasPrefix(ns, "http://www.openmicroscopy.org/Schemas/OME/") ||
				strings.HasPrefix(ns, "http://www.openmicroscopy.org/XMLschemas/OME/")), nil
		}
		if text, ok := token.(xml.CharData); ok && len(bytes.TrimSpace(text)) != 0 {
			return false, nil
		}
	}
}

func (s *fieldSource) decode(f metadata.Field) error {
	e := s.entry
	var err error
	switch {
	case e.tag != xmpTag:
		if f == metadata.Description && (e.typ == 2 || e.typ == 129) {
			s.structural, err = structuralDescription(e.data)
			if s.structural || err != nil {
				break
			}
		}
		var values []string
		values, err = packet.ParseTIFFText(f, e.typ, e.data)
		if err == nil {
			s.fields = metadata.Fields{f: values}
		}
	case e.typ != 1:
		err = fmt.Errorf("%w: TIFF XMP uses type %d", metadata.ErrUnsupported, e.typ)
	case packet.WideXMP(e.data):
		err = fmt.Errorf("%w: TIFF UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
	default:
		s.fields, err = packet.ParseXMP(e.data, maxMetadata)
	}
	return err
}

func readFields(ctx context.Context, d directory) (*pageMetadata, error) {
	m := &pageMetadata{fields: metadata.Fields{}, sources: make(map[uint16]*fieldSource)}
	for _, e := range d.entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, known := nativeTags[e.tag]
		if !known {
			continue
		}
		if len(e.data) > maxMetadata-m.size {
			return nil, fmt.Errorf("%w: TIFF page metadata exceeds size limit", metadata.ErrUnsupported)
		}
		m.size += len(e.data)
		f := packet.TIFFTextField(e.tag)
		// Unknown TIFF types have no defined element width. Their raw IFD
		// entry survives rewriting, but a payload cannot be located safely.
		if e.data != nil {
			m.native = append(m.native, metadata.NativeBlock{Standard: n.standard, Name: n.name, Data: e.data})
		} else if f == "" && e.tag != xmpTag {
			m.warnings = append(m.warnings, fmt.Sprintf("TIFF: cannot extract %s with type %d", n.name, e.typ))
		}
		if f == "" && e.tag != xmpTag {
			continue
		}
		s := &fieldSource{entry: e, nativeIndex: len(m.native) - 1}
		if first := m.sources[e.tag]; first != nil {
			if !first.duplicate {
				m.warnings = append(m.warnings, fmt.Sprintf("TIFF: repeated %s tag, using the first", n.name))
				first.duplicate = true
			}
			m.repeated = append(m.repeated, s)
			continue
		}
		m.sources[e.tag] = s
		err := s.decode(f)
		if e.tag != xmpTag {
			maps.Copy(m.fields, s.fields)
		}
		if err != nil {
			if !errors.Is(err, metadata.ErrUnsupported) {
				return nil, fmt.Errorf("TIFF %s: %w", n.name, err)
			}
			s.opaque = true
			m.warnings = append(m.warnings, err.Error())
		}
	}
	if x := m.sources[xmpTag]; x != nil {
		for f := range packet.XMPFieldOrder() {
			values := x.fields[f]
			if len(values) == 0 {
				continue
			}
			if old := m.fields[f]; len(old) != 0 && !slices.Equal(values, old) {
				m.warnings = append(m.warnings, fmt.Sprintf("TIFF: conflicting %s in XMP and TIFF tags, using XMP", f))
			}
			m.fields[f] = values
		}
	}
	return m, ctx.Err()
}

// The XMP packet takes priority over separate text tags and capture fields.
func (m *pageMetadata) origins() metadata.FieldSources {
	var origins metadata.FieldSources
	record := func(s *fieldSource) {
		if s != nil && len(s.fields) != 0 && s.data != nil {
			origins.RecordBlock(s.nativeIndex, m.native[s.nativeIndex], s.fields)
		}
	}
	record(m.sources[xmpTag])
	for tag, s := range m.sources {
		if tag != xmpTag {
			record(s)
		}
	}
	for f, values := range m.capture {
		if f == metadata.Comments {
			origins.Record("EXIF", "UserComment", metadata.Fields{f: values})
		} else {
			origins.Record("TIFF", "IFD", metadata.Fields{f: values})
		}
	}
	for _, s := range m.repeated {
		if err := s.decode(packet.TIFFTextField(s.tag)); err == nil {
			record(s)
		}
	}
	return origins
}

// Resolve each field's storage using the original directory. Subsequent
// operations on that field in the same patch keep the same destinations.
func (m *pageMetadata) changes(ctx context.Context, p metadata.Patch, standard string) (map[uint16]*replacement, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pending := make(map[uint16]metadata.Patch)
	for _, change := range p {
		tag := packet.TIFFTextTag(change.Field)
		found := false
		for _, k := range []uint16{tag, xmpTag} {
			s := m.sources[k]
			if s == nil {
				continue
			}
			if s.duplicate || s.opaque {
				return nil, fmt.Errorf("%w: ambiguous or unsupported TIFF %s for %s", metadata.ErrUnsupported, nativeTags[k].name, change.Field)
			}
			if _, present := s.fields[change.Field]; present {
				pending[k] = append(pending[k], change)
				found = true
			}
		}
		if found {
			continue
		}
		dest := xmpTag
		if standard == "TIFF" && !metadata.ExtendedField(change.Field) {
			if s := m.sources[tag]; s != nil && s.structural {
				if change.Op == metadata.Remove {
					continue
				}
				return nil, fmt.Errorf("%w: TIFF ImageDescription contains an image layout", metadata.ErrUnsupported)
			}
			if tag == 0 {
				if change.Op == metadata.Remove {
					continue
				}
				return nil, fmt.Errorf("%w: no TIFF text tag for %s", metadata.ErrUnsupported, change.Field)
			}
			dest = tag
		}
		pending[dest] = append(pending[dest], change)
	}
	out := make(map[uint16]*replacement)
	size := m.size
	for _, tag := range slices.Sorted(maps.Keys(pending)) {
		patch := pending[tag]
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := m.sources[tag]
		var original, next []byte
		var err error
		typ := uint16(2) // TIFF ASCII is the default for new native text.
		if s != nil {
			original, typ = s.data, s.typ
		}
		if tag == xmpTag {
			typ = 1 // XMLPacket is stored as BYTE, without a trailing NUL.
			next, err = rewriteXMLPacket(s, patch)
		} else {
			next, err = rewriteText(s, tag, typ, patch)
		}
		if err != nil {
			return nil, err
		}
		if bytes.Equal(original, next) {
			continue
		}
		size += len(next) - len(original)
		if next == nil {
			out[tag] = nil
		} else {
			out[tag] = &replacement{typ: typ, count: uint64(len(next)), data: next}
		}
	}
	if size > maxMetadata {
		return nil, fmt.Errorf("%w: rewritten TIFF page metadata exceeds size limit", metadata.ErrUnsupported)
	}
	return out, ctx.Err()
}

func rewriteXMLPacket(s *fieldSource, p metadata.Patch) ([]byte, error) {
	if s != nil {
		return packet.RewriteXMP(s.data, p, maxMetadata)
	}
	caps := metadata.Capabilities{CanRewriteLosslessly: true, Fields: packet.XMPFields()}
	final, err := caps.Apply(nil, p)
	if err != nil || len(final) == 0 {
		return nil, err
	}
	return packet.RewriteXMP(nil, p, maxMetadata)
}

func rewriteText(s *fieldSource, tag, typ uint16, p metadata.Patch) ([]byte, error) {
	f := packet.TIFFTextField(tag)
	caps := metadata.Capabilities{Format: "TIFF", CanRewriteLosslessly: true, Fields: map[metadata.Field]metadata.FieldCapabilities{f: {Set: true, Remove: true}}}
	for _, c := range p {
		if len(c.Values) > 1 {
			return nil, fmt.Errorf("%w: TIFF %s accepts one value", metadata.ErrUnsupported, f)
		}
	}
	var old metadata.Fields
	if s != nil {
		old = s.fields
	}
	fields, err := caps.Apply(old, p)
	if err != nil {
		return nil, err
	}
	if s != nil && slices.Equal(fields[f], old[f]) {
		return s.data, nil
	}
	if len(fields[f]) == 0 {
		return nil, nil
	}
	v := fields[f][0]
	if len(v) >= maxMetadata {
		return nil, fmt.Errorf("%w: TIFF %s exceeds size limit", metadata.ErrUnsupported, f)
	}
	if err := packet.ValidateTIFFText(f, typ, v); err != nil {
		return nil, err
	}
	buf := make([]byte, len(v)+1)
	copy(buf, v)
	if f == metadata.Description {
		layout, err := structuralDescription(buf)
		if err != nil {
			return nil, err
		}
		if layout {
			return nil, fmt.Errorf("%w: caption would be interpreted as a TIFF image layout", metadata.ErrUnsupported)
		}
	}
	return buf, nil
}
