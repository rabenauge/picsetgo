// Package heif inspects and edits the primary image of AVIF, HEIC and HEIF
// still pictures. Register a separate [Adapter] for each key, using the zero
// value for "avif" and setting Format for "heic" or "heif".
//
// The reader reports available sample depths, associated alpha and color
// profiles. Edits to EXIF and XMP items preserve encoded image data and
// require no pixel decoder.
package heif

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

const (
	maxMetadata = 16 << 20
	maxChanges  = 16 << 10
)

// Adapter handles one format. Format defaults to "avif". NewFieldStandard
// defaults to "XMP". Set it to "EXIF" for new fields representable in EXIF.
type Adapter struct {
	Format           string
	NewFieldStandard string
}

func (a Adapter) Capabilities() metadata.Capabilities {
	format := a.Format
	if format == "" {
		format = "avif"
	}
	switch format {
	case "avif", "heic", "heif":
		return metadata.Capabilities{Format: format, SupportedStandards: []string{"EXIF", "XMP", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}.Describe()
	default:
		return metadata.Capabilities{}
	}
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	c := a.Capabilities()
	if !c.CanRewriteLosslessly {
		return unsupported("adapter format " + a.Format)
	}
	switch a.NewFieldStandard {
	case "", xmpKind, exifKind:
	default:
		return unsupported("metadata standard " + a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(c, p, maxChanges, maxMetadata)
}

type itemPacket struct {
	itemInfo
	data        []byte
	fields      metadata.Fields
	tiffStart   int
	unsupported error
}

type packets struct {
	list []itemPacket
	size int
}

func (d *container) readPackets(ctx context.Context) (packets, error) {
	var ps packets
	for _, item := range d.infos {
		if err := ctx.Err(); err != nil {
			return ps, err
		}
		if _, describesPrimary := d.descriptions[item.id]; !describesPrimary || item.kind == "" {
			continue
		}
		index, ok := d.locByID[item.id]
		if !ok {
			return ps, fmt.Errorf("%w: missing location for item %d", errMalformed, item.id)
		}
		p := itemPacket{itemInfo: item}
		var err error
		p.data, err = d.itemData(d.locations[index], maxMetadata-ps.size)
		if err != nil {
			return ps, err
		}
		ps.size += len(p.data)
		switch {
		case item.opaque:
			err = unsupported("encoded or protected " + item.kind + " item")
		case item.kind == exifKind:
			if len(p.data) < 4 || uint64(be.Uint32(p.data)) >= uint64(len(p.data)-4) {
				return ps, fmt.Errorf("%w: EXIF TIFF header offset", errMalformed)
			}
			p.tiffStart = 4 + int(be.Uint32(p.data))
			p.fields, err = packet.ParseEXIF(p.data[p.tiffStart:], maxMetadata)
		case packet.WideXMP(p.data):
			err = unsupported("UTF-16/32 XMP is available as native data")
		default:
			p.fields, err = packet.ParseXMP(p.data, maxMetadata)
		}
		if err != nil && !errors.Is(err, metadata.ErrUnsupported) {
			return ps, fmt.Errorf("HEIF item %d (%s): %w", item.id, item.kind, err)
		}
		p.unsupported = err
		ps.list = append(ps.list, p)
	}
	return ps, nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	format := a.Capabilities().Format
	if format == "" {
		return nil, unsupported("adapter format " + a.Format)
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	d, err := parseContainer(ctx, format, data)
	if err != nil {
		return nil, err
	}
	ps, err := d.readPackets(ctx)
	if err != nil {
		return nil, err
	}
	tech := &metadata.TechnicalMetadata{ByteOrder: "big", FileSize: int64(len(data))}
	if format == "avif" {
		tech.Compression = "AV1"
	} else if format == "heic" {
		tech.Compression = "HEVC"
	}
	m := &metadata.Metadata{Technical: tech, Format: format, Fields: metadata.Fields{}}
	if err := d.readProperties(ctx, m, maxMetadata-ps.size); err != nil {
		return nil, err
	}
	base := len(m.Native)
	for _, p := range ps.list {
		m.Native = append(m.Native, metadata.NativeBlock{
			Standard: p.kind, Name: p.kind, Source: fmt.Sprintf("item %d", p.id), Data: bytes.Clone(p.data),
		})
		if p.unsupported != nil {
			m.Warnings = append(m.Warnings, p.unsupported.Error())
		}
	}
	var repeated []int
	for _, kind := range []string{xmpKind, exifKind} {
		count := 0
		for i, p := range ps.list {
			if p.kind != kind {
				continue
			}
			count++
			if count == 2 {
				m.Warnings = append(m.Warnings, fmt.Sprintf("HEIF: repeated %s items describe the primary image", kind))
			}
			if count > 1 {
				repeated = append(repeated, i)
				continue
			}
			m.FieldSources.RecordBlock(base+i, m.Native[base+i], p.fields)
			for _, field := range packet.FillMissing(m.Fields, p.fields) {
				m.Warnings = append(m.Warnings, fmt.Sprintf("HEIF: conflicting %s in XMP and EXIF; using XMP", field))
			}
		}
	}
	for _, i := range repeated {
		m.FieldSources.RecordBlock(base+i, m.Native[base+i], ps.list[i].fields)
	}
	return m.WithDetails(), nil
}

type itemEdit struct {
	id   uint32 // Zero creates a new item.
	kind string
	data []byte
}

func (a Adapter) edit(d *container, ps packets, patch metadata.Patch) ([]itemEdit, error) {
	byKind := make(map[string]itemPacket)
	duplicate := make(map[string]bool)
	for _, p := range ps.list {
		if _, ok := byKind[p.kind]; ok {
			duplicate[p.kind] = true
		}
		byKind[p.kind] = p
	}
	pending := make(map[string]metadata.Patch)
	created := make(map[metadata.Field]bool)
	for _, change := range patch {
		found := false
		for _, kind := range []string{xmpKind, exifKind} {
			p, exists := byKind[kind]
			if !exists || (kind == exifKind && !packet.SupportsEXIFField(change.Field)) {
				continue
			}
			if duplicate[kind] || p.unsupported != nil {
				return nil, unsupported("ambiguous or opaque " + kind + " metadata item for " + string(change.Field))
			}
			if _, present := p.fields[change.Field]; present {
				pending[kind] = append(pending[kind], change)
				found = true
			}
		}
		if !found && (change.Op != metadata.Remove || created[change.Field]) {
			kind := xmpKind
			if a.NewFieldStandard == exifKind && packet.SupportsEXIFField(change.Field) {
				kind = exifKind
			}
			pending[kind] = append(pending[kind], change)
			created[change.Field] = true
		}
	}
	var edits []itemEdit
	size := ps.size
	for _, kind := range []string{exifKind, xmpKind} {
		changes := pending[kind]
		if len(changes) == 0 {
			continue
		}
		p := byKind[kind]
		if p.id == 0 {
			final, err := a.Capabilities().Apply(nil, changes)
			if err != nil {
				return nil, err
			}
			if len(final) == 0 {
				continue
			}
		}
		var next []byte
		var err error
		if kind == exifKind {
			header := p.data[:p.tiffStart]
			if p.id == 0 {
				header = make([]byte, 4)
			}
			var tiff []byte
			tiff, err = packet.RewriteEXIF(p.data[p.tiffStart:], changes, maxMetadata-len(header))
			next = append(bytes.Clone(header), tiff...)
		} else {
			next, err = packet.RewriteXMP(p.data, changes, maxMetadata)
		}
		if err != nil {
			return nil, fmt.Errorf("HEIF %s edit: %w", kind, err)
		}
		if !bytes.Equal(p.data, next) {
			if d.descriptions[p.id] {
				return nil, unsupported("metadata item also describes a secondary image")
			}
			edits = append(edits, itemEdit{id: p.id, kind: kind, data: next})
			size += len(next) - len(p.data)
		}
	}
	if size > maxMetadata {
		return nil, unsupported("rewritten metadata exceeds 16 MiB")
	}
	return edits, nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseContainer(ctx, a.Capabilities().Format, data)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	ps, err := d.readPackets(ctx)
	if err != nil {
		return err
	}
	var properties metadata.Metadata
	if err := d.readProperties(ctx, &properties, maxMetadata-ps.size); err != nil {
		return err
	}
	for _, native := range properties.Native {
		ps.size += len(native.Data)
	}
	edits, err := a.edit(d, ps, p)
	if err != nil {
		return err
	}
	if len(edits) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	return d.write(ctx, dst, edits)
}
