// Package openexr inspects OpenEXR headers under the registry key "openexr".
// [Adapter] reads channel and compression information and edits comments
// and [Owner] on one part. Part indices start at zero. Privacy cleanup
// covers all parts. Pixel chunks retain their original encoding.
package openexr

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Owner is the OpenEXR image owner field.
const Owner metadata.Field = "owner"

// Adapter reads metadata from one part of an OpenEXR file and rewrites that
// part's comments and owner attributes. All pixel chunks are copied verbatim.
type Adapter struct {
	Part int // Zero-based part index. The default is the first part.
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "openexr", SupportedStandards: []string{"OpenEXR"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Comments: {Read: true, Set: true, Remove: true},
			Owner:             {Read: true, Set: true, Remove: true},
		},
	}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if a.Part < 0 {
		return fmt.Errorf("%w: negative OpenEXR part index", metadata.ErrInvalidPatch)
	}
	if len(p) > maxAttributes {
		return fmt.Errorf("%w: too many OpenEXR field operations", metadata.ErrInvalidPatch)
	}
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	for _, c := range p {
		for _, v := range c.Values {
			if len(v) > maxHeaderBytes-attributeSize(string(c.Field), "string", 0) || strings.ContainsRune(v, 0) {
				return fmt.Errorf("%w: OpenEXR text exceeds the header budget or contains NUL", metadata.ErrInvalidPatch)
			}
		}
	}
	return nil
}

func (a Adapter) selectPart(h *header) (partHeader, error) {
	if a.Part < 0 || a.Part >= len(h.parts) {
		return partHeader{}, fmt.Errorf("%w: OpenEXR part %d is outside %d available parts", metadata.ErrUnsupported, a.Part, len(h.parts))
	}
	return h.parts[a.Part], nil
}

func attributeSize(name, kind string, payload int) int {
	return len(name) + 1 + len(kind) + 1 + 4 + payload
}

func attributePrefix(dst []byte, name, kind string, size int) []byte {
	dst = append(dst, name...)
	dst = append(dst, 0)
	dst = append(dst, kind...)
	dst = append(dst, 0)
	return little.AppendUint32(dst, uint32(size))
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	h, err := readHeader(ctx, src)
	if err != nil {
		return nil, err
	}
	p, err := a.selectPart(h)
	if err != nil {
		return nil, err
	}
	index := a.Part
	var hdr metadata.HDRMetadata
	m := &metadata.Metadata{
		Color: &metadata.ColorMetadata{TransferFunction: "Linear"}, Technical: p.technical(&hdr), HDR: &hdr, Format: "openexr", Variant: p.kind, Width: p.width, Height: p.height,
		Fields: metadata.Fields{}, PageIndex: &index, PageCount: len(h.parts),
		Native: make([]metadata.NativeBlock, 0, len(p.attrs)),
	}
	for _, attr := range p.attrs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		size := len(attr.value)
		raw := attributePrefix(make([]byte, 0, attributeSize(attr.name, attr.kind, size)), attr.name, attr.kind, size)
		raw = append(raw, attr.value...)
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "OpenEXR", Name: attr.name, Data: raw})
		if attr.name == "chromaticities" && attr.kind == "chromaticities" && size == 32 {
			var xy [8]float64
			valid := true
			for i := range xy {
				v := float64(math.Float32frombits(little.Uint32(attr.value[i*4:])))
				if math.IsNaN(v) || math.IsInf(v, 0) {
					valid = false
					break
				}
				xy[i] = v
			}
			if valid {
				m.Color.SetChromaticities(xy)
			}
		}
		if attr.name == "toneMapping" && attr.kind == "string" && utf8.Valid(attr.value) && bytes.IndexByte(attr.value, 0) < 0 {
			hdr.ToneMapping = string(attr.value)
		}
		field := metadata.Field(attr.name)
		if field == metadata.Comments || field == Owner {
			if attr.kind == "string" && utf8.Valid(attr.value) && bytes.IndexByte(attr.value, 0) < 0 {
				m.Fields[field] = []string{string(attr.value)}
				i := len(m.Native) - 1
				m.FieldSources.RecordBlock(i, m.Native[i], metadata.Fields{field: m.Fields[field]})
			} else {
				m.Warnings = append(m.Warnings, fmt.Sprintf("OpenEXR %s is available only as a raw attribute", attr.name))
			}
		}
	}
	return m.WithDetails(), ctx.Err()
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, patch metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(patch); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	h, err := readHeader(ctx, bytes.NewReader(data))
	if err != nil {
		return err
	}
	p, err := a.selectPart(h)
	if err != nil {
		return err
	}
	tableEnd, err := validateChunks(ctx, data, h)
	if err != nil {
		return err
	}

	changes := make(map[string]metadata.Change)
	for _, change := range patch {
		changes[string(change.Field)] = change
	}
	part, changed, err := rewritePart(data, p, h, changes)
	if err != nil {
		return err
	}
	if !changed {
		return streamio.Write(ctx, dst, data)
	}

	return writeHeaderChange(ctx, dst, data, h, tableEnd, p.start, p.end, part)
}

func writeHeaderChange(ctx context.Context, dst io.Writer, data []byte, h *header, tableEnd, start, end int, part []byte) error {
	// Header edits shift the starts of all chunks together, including chunks
	// belonging to untouched parts. Leave the entire chunk region verbatim.
	delta := len(part) - (end - start)
	if len(data)+delta > imagelimit.MaxBytes {
		return fmt.Errorf("%w: rewritten OpenEXR exceeds file size limit", metadata.ErrUnsupported)
	}
	if delta != 0 {
		for pos := h.end; pos < tableEnd; pos += 8 {
			if err := ctx.Err(); err != nil {
				return err
			}
			old := int64(little.Uint64(data[pos:]))
			little.PutUint64(data[pos:], uint64(old+int64(delta)))
		}
	}
	for _, span := range [][]byte{data[:start], part, data[end:]} {
		if err := streamio.Write(ctx, dst, span); err != nil {
			return err
		}
	}
	return nil
}

func rewritePart(data []byte, p partHeader, h *header, changes map[string]metadata.Change) ([]byte, bool, error) {
	// At most two attributes can change. Copy untouched spans with their
	// original field order, types and encodings.
	var part []byte
	pos, count := p.start, h.attrCount
	for _, attr := range p.attrs {
		change, ok := changes[attr.name]
		if !ok {
			continue
		}
		delete(changes, attr.name)
		if attr.kind != "string" {
			return nil, false, fmt.Errorf("%w: OpenEXR %q is not a string attribute", metadata.ErrUnsupported, attr.name)
		}
		if change.Op == metadata.Set && string(attr.value) == change.Values[0] {
			continue
		}
		part = append(part, data[pos:attr.start]...)
		pos = attr.end
		if change.Op == metadata.Set {
			value := change.Values[0]
			part = attributePrefix(part, attr.name, "string", len(value))
			part = append(part, value...)
		} else {
			count--
		}
	}
	if pos != p.start {
		part = append(part, data[pos:p.end]...)
	}
	for _, field := range []metadata.Field{metadata.Comments, Owner} {
		change, ok := changes[string(field)]
		if !ok || change.Op == metadata.Remove {
			continue
		}
		if pos == p.start {
			part = append(part, data[p.start:p.end]...)
			pos = p.end
		}
		value := change.Values[0]
		part = attributePrefix(part, string(field), "string", len(value))
		part = append(part, value...)
		count++
	}
	if pos == p.start {
		return nil, false, nil
	}
	if count > maxAttributes || h.end+len(part)-(p.end-p.start) > maxHeaderBytes {
		return nil, false, fmt.Errorf("%w: rewritten OpenEXR exceeds header limits", metadata.ErrUnsupported)
	}
	return part, true, nil
}

// Sanitize filters all part headers and adjusts every chunk offset together.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	h, err := readHeader(ctx, bytes.NewReader(data))
	if err != nil {
		return err
	}
	tableEnd, err := validateChunks(ctx, data, h)
	if err != nil {
		return err
	}
	var out []byte
	pos := 0
	for _, part := range h.parts {
		for _, a := range part.attrs {
			switch a.name {
			case "channels", "compression", "dataWindow", "displayWindow", "lineOrder", "pixelAspectRatio", "screenWindowCenter", "screenWindowWidth", "tiles", "type", "name", "version", "chunkCount", "maxSamplesPerPixel", "chromaticities", "adoptedNeutral", "whiteLuminance", "multiView", "view", "envmap", "deepImageState", "framesPerSecond", "dwaCompressionLevel":
				continue
			case "copyright":
				if p&metadata.KeepCopyright != 0 {
					continue
				}
			case "capDate", "utcOffset":
				if !p.Removes(metadata.RemovePersonalData) {
					continue
				}
			default:
				if !p.Removes(metadata.StripMetadata) && !packet.PrivateName(a.name, p) && !(a.kind == "preview" && p.Removes(metadata.RemoveThumbnails)) {
					continue
				}
			}
			out = append(out, data[pos:a.start]...)
			pos = a.end
		}
	}
	out = append(out, data[pos:h.end]...)
	return writeHeaderChange(ctx, dst, data, h, tableEnd, 0, h.end, out)
}
