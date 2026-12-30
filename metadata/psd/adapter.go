package psd

import (
	"bytes"
	"context"
	"crypto/md5" // Photoshop's IPTC digest resource is defined as MD5.
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"strconv"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	resolutionID = 1005
	exifID       = 1058
	exif3ID      = 1059
	iptcID       = 1028
	iccID        = 1039
	xmpID        = 1060
	digestID     = 1061
	maxMetadata  = 16 << 20 // Aggregate recognized image resource payloads.
)

var resourceNames = map[uint16]struct{ standard, name string }{
	resolutionID: {"Photoshop", "ResolutionInfo"},
	exifID:       {"EXIF", "ExifData1"},
	exif3ID:      {"EXIF", "ExifData3"},
	iptcID:       {"IPTC", "IPTC-NAA"},
	iccID:        {"ICC", "ICCProfile"},
	xmpID:        {"XMP", "XMP"},
	digestID:     {"Photoshop", "IPTCDigest"},
}

// Adapter reads XMP first and updates existing XMP, EXIF and IPTC copies of
// an edited field. NewFieldStandard selects "XMP" (the default) or "IPTC".
type Adapter struct{ NewFieldStandard string }

func (Adapter) Capabilities() metadata.Capabilities {
	fields := packet.XMPAndIIMFields()
	fields[metadata.Copyright] = metadata.FieldCapabilities{Read: true}
	fields[metadata.Software] = metadata.FieldCapabilities{Read: true}
	return metadata.Capabilities{Format: "psd", SupportedStandards: []string{"Photoshop", "EXIF", "XMP", "IPTC", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: fields}.Describe()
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

var fieldPriority = [...]uint16{xmpID, iptcID, exifID, exif3ID}

type resourceMetadata struct {
	sources  map[uint16]*source
	fields   metadata.Fields
	warnings []string
	size     int
}

func resourceFields(id uint16, data []byte) (fields metadata.Fields, parseErr error) {
	switch id {
	case exifID, exif3ID:
		fields, parseErr = packet.ParseEXIF(data, maxMetadata)
		if parseErr != nil {
			parseErr = fmt.Errorf("%w: PSD EXIF: %v", metadata.ErrUnsupported, parseErr)
		}
		for f := range fields {
			if !packet.PhotoDirectoryField(f) {
				delete(fields, f)
			}
		}
	case iptcID:
		fields, parseErr = packet.ParseIIM(data, maxMetadata)
	case xmpID:
		if packet.WideXMP(data) {
			parseErr = fmt.Errorf("%w: UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
		} else {
			fields, parseErr = packet.ParseXMP(data, maxMetadata)
		}
	}
	return fields, parseErr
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
		s.fields, parseErr = resourceFields(r.id, r.data)
		if parseErr != nil {
			if !errors.Is(parseErr, metadata.ErrUnsupported) {
				return nil, nil, fmt.Errorf("PSD %s: %w", name.name, parseErr)
			}
			s.opaque = true
			m.warnings = append(m.warnings, parseErr.Error())
		}
	}
	for _, id := range fieldPriority {
		if s := m.sources[id]; s != nil {
			for _, f := range packet.FillMissing(m.fields, s.fields) {
				m.warnings = append(m.warnings, fmt.Sprintf("PSD: conflicting %s in metadata resources, using first value", f))
			}
		}
	}
	// Both 16.16 densities are in pixels per inch regardless of display units.
	hasResolution := len(m.fields[metadata.XResolution])+len(m.fields[metadata.YResolution])+len(m.fields[metadata.ResolutionUnit]) > 0
	if s := m.sources[resolutionID]; s != nil && len(s.data) == 16 && !s.duplicate && !hasResolution {
		maps.Copy(m.fields, resolutionFields(s.data))
	}
	return d, m, ctx.Err()
}

func resolutionFields(data []byte) metadata.Fields {
	x, y := binary.BigEndian.Uint32(data), binary.BigEndian.Uint32(data[8:])
	if x == 0 || y == 0 {
		return nil
	}
	return metadata.Fields{
		metadata.XResolution:    {strconv.FormatFloat(float64(x)/65536, 'f', -1, 64)},
		metadata.YResolution:    {strconv.FormatFloat(float64(y)/65536, 'f', -1, 64)},
		metadata.ResolutionUnit: {"2"},
	}
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, m, err := open(ctx, src)
	if err != nil {
		return nil, err
	}
	be := binary.BigEndian
	tech := &metadata.TechnicalMetadata{ByteOrder: "big", Compression: d.compression, FormatVersion: fmt.Sprint(be.Uint16(d.before[4:]))}
	if tech.Compression != "" {
		tech.Lossless = new(true)
	}
	tech.SetChannels(int(be.Uint16(d.before[12:])), int(be.Uint16(d.before[22:])))
	tech.ColorModel = d.colorModel()
	result := &metadata.Metadata{Technical: tech, Format: "psd", Variant: d.variant, Width: d.width, Height: d.height, Fields: m.fields, Warnings: m.warnings}
	if err := d.inspectLayers(ctx, result); err != nil {
		return nil, err
	}
	nativeIndex := make(map[uint16][]int)
	badThumbnail := false
	for _, r := range d.resources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if r.sig != "8BIM" {
			continue
		}
		if r.id == 1033 || r.id == 1036 {
			*result.Document.HasThumbnail = true
			if p, ok := r.thumbnail(); ok {
				result.Previews = append(result.Previews, p)
			} else if !badThumbnail {
				result.Warnings = append(result.Warnings, "PSD: ignored invalid thumbnail header")
				badThumbnail = true
			}
		}
		if name, ok := resourceNames[r.id]; ok {
			nativeIndex[r.id] = append(nativeIndex[r.id], len(result.Native))
			result.Native = append(result.Native, metadata.NativeBlock{Standard: name.standard, Name: name.name, Data: bytes.Clone(r.data)})
		}
	}
	for _, id := range fieldPriority {
		if s := m.sources[id]; s != nil {
			i := nativeIndex[id][0]
			result.FieldSources.RecordBlock(i, result.Native[i], s.fields)
		}
	}
	for _, i := range nativeIndex[resolutionID] {
		if data := result.Native[i].Data; len(data) == 16 {
			result.FieldSources.RecordBlock(i, result.Native[i], resolutionFields(data))
		}
	}
	for _, id := range fieldPriority {
		indices := nativeIndex[id]
		if len(indices) < 2 {
			continue
		}
		for _, i := range indices[1:] {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if fields, err := resourceFields(id, result.Native[i].Data); err == nil {
				result.FieldSources.RecordBlock(i, result.Native[i], fields)
			}
		}
	}
	return result.WithDetails(), nil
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
		target := f
		if _, exists := m.fields[f]; !exists && change.Op == metadata.Set {
			if other := packet.IPTCCompanion(f); other != "" {
				target = other
			}
		}
		for _, id := range []uint16{xmpID, iptcID, exifID, exif3ID} {
			s := m.sources[id]
			if s == nil || ((id == exifID || id == exif3ID) && !packet.PhotoDirectoryField(f)) || (id == iptcID && !packet.SupportsIIMField(f)) {
				continue
			}
			if s.duplicate || s.opaque {
				return nil, fmt.Errorf("%w: ambiguous or unsupported PSD %s for %s", metadata.ErrUnsupported, resourceNames[id].name, f)
			}
			if _, exists := s.fields[target]; exists {
				pending[id] = append(pending[id], change)
				found = true
			}
		}
		if !found && change.Op != metadata.Remove {
			id := uint16(xmpID)
			if a.NewFieldStandard == "IPTC" && f != metadata.Comments && (!metadata.ExtendedField(f) || packet.SupportsIIMField(f)) {
				id = iptcID
			}
			pending[id] = append(pending[id], change)
		}
	}
	out := make(map[uint16][]byte)
	for _, id := range []uint16{xmpID, iptcID, exifID, exif3ID} {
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
		} else if id == exifID || id == exif3ID {
			next, err = packet.RewriteEXIF(original, patch, maxMetadata)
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
	if touched[metadata.XResolution] && touched[metadata.YResolution] && touched[metadata.ResolutionUnit] {
		if err := m.editResolution(out, final); err != nil {
			return nil, err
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

func (m *resourceMetadata) editResolution(out map[uint16][]byte, final metadata.Fields) error {
	s := m.sources[resolutionID]
	if s != nil && (s.duplicate || len(s.data) != 16) {
		return fmt.Errorf("%w: ambiguous Photoshop resolution", metadata.ErrUnsupported)
	}
	if len(final[metadata.XResolution])+len(final[metadata.YResolution])+len(final[metadata.ResolutionUnit]) == 0 {
		if s != nil {
			out[resolutionID] = nil
		}
		return nil
	}
	dpi := final.PrintResolution()
	if dpi == nil {
		return fmt.Errorf("%w: incomplete Photoshop print resolution", metadata.ErrUnsupported)
	}
	data := []byte{0, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 1, 0, 1}
	if s != nil {
		data = bytes.Clone(s.data)
	}
	for i, v := range []float64{dpi.X, dpi.Y} {
		n := math.Round(v * 65536)
		if n < 1 || n > math.MaxUint32 {
			return fmt.Errorf("%w: Photoshop resolution outside 16.16 range", metadata.ErrUnsupported)
		}
		binary.BigEndian.PutUint32(data[i*8:], uint32(n))
	}
	out[resolutionID] = data
	return nil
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

func (d *document) colorModel() string {
	return map[uint16]string{0: "Bitmap", 1: "Gray", 2: "Indexed", 3: "RGB", 4: "CMYK", 7: "Multichannel", 8: "Duotone", 9: "Lab"}[binary.BigEndian.Uint16(d.before[24:])]
}

func (Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	d, m, err := open(ctx, src)
	if err != nil {
		return err
	}
	if profile != nil {
		if err := metadata.ValidateICCProfile(profile, d.colorModel()); err != nil {
			return err
		}
	}
	found := false
	for _, r := range d.resources {
		if r.id == iccID && r.sig == "8BIM" {
			if found && profile != nil {
				return fmt.Errorf("%w: repeated PSD ICC resource", metadata.ErrUnsupported)
			}
			found = true
			m.size -= len(r.data)
		}
	}
	if m.size+len(profile) > maxMetadata {
		return fmt.Errorf("%w: PSD metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}
	if !found && profile == nil {
		return d.rewrite(ctx, dst, nil)
	}
	return d.rewrite(ctx, dst, map[uint16][]byte{iccID: profile})
}
