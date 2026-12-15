// Package jpeg2000 inspects JPEG 2000 images without decoding samples.
// [Adapter] uses the key "jp2" for JP2 containers. It edits XMP and EXIF
// metadata, exposes native ICC and IPTC data and preserves the codestream.
//
// [CodestreamAdapter] uses the read-only key "j2k" for raw codestreams.
// It reads dimensions, tile geometry and component precision from SIZ.
package jpeg2000

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxMetadata      = 16 << 20
	maxChanges       = 16 << 10
	maxMetadataBoxes = 1 << 10

	exifUUID      = "JpgTiffExif->JP2"
	adobeEXIFUUID = "\x05\x37\xcd\xab\x9d\x0c\x44\x31\xa7\x2a\xfa\x56\x1f\x2a\x11\x3e"
	xmpUUID       = "\xbe\x7a\xcf\xcb\x97\xa9\x42\xe8\x9c\x71\x99\x94\x91\xe3\xaf\xac"
	iptcUUID      = "\x33\xc7\xa4\xd2\xb8\x1d\x47\x23\xa0\xba\xf1\xa3\xe0\x97\xad\x38"
	adobeIPTCUUID = "\x09\xa1\x4e\x97\xc0\xb4\x42\xe0\xbe\xbf\x36\xdf\x6f\x0c\xe3\x6f"
	geoJP2UUID    = "\xb1\x4b\xf8\xbd\x08\x3d\x4b\x43\xa5\xae\x8c\xd7\xd5\xa6\xce\x03"
	exifPrefix    = "Exif\x00\x00"
)

// Adapter edits EXIF and XMP fields in a JP2 file. New fields use XMP
// by default. Set NewFieldStandard to "EXIF" for supported new fields.
type Adapter struct {
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "jp2", SupportedStandards: []string{"EXIF", "XMP", "IPTC", "ICC", "GeoTIFF"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPFields()}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	switch a.NewFieldStandard {
	case "", "EXIF", "XMP":
	default:
		return fmt.Errorf("%w: JP2 metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	return packet.ValidateTextPatch(a.Capabilities(), p, maxChanges, maxMetadata)
}

type textPacket struct {
	index        int
	standard, id string
	data         []byte
	fields       metadata.Fields
	opaque       bool
}

type inspection struct {
	info *metadata.Metadata
	text []textPacket
	size int
}

func metadataLimit() error {
	return fmt.Errorf("%w: JP2 metadata exceeds 16 MiB", metadata.ErrUnsupported)
}

func (out *inspection) addNative(b metadata.NativeBlock) error {
	if len(b.Data) > maxMetadata-out.size {
		return metadataLimit()
	}
	if len(out.info.Native) == maxMetadataBoxes {
		return fmt.Errorf("%w: too many JP2 metadata boxes", metadata.ErrUnsupported)
	}
	out.info.Native = append(out.info.Native, b)
	out.size += len(b.Data)
	return nil
}

func (d *document) inspect(ctx context.Context) (*inspection, error) {
	header, profiles, err := d.readHeader(ctx)
	if err != nil {
		return nil, err
	}
	m, err := header.metadata("jp2")
	if err != nil {
		return nil, err
	}
	out := &inspection{info: m}
	for _, profile := range profiles {
		if err := out.addNative(metadata.NativeBlock{Standard: "ICC", Name: "colr", Source: "jp2h", Data: profile}); err != nil {
			return nil, err
		}
	}
	for i, b := range d.boxes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch b.kind {
		case "xml ":
			if err := out.addNative(metadata.NativeBlock{Standard: "XML", Name: b.kind, Data: b.payload}); err != nil {
				return nil, err
			}
		case "uuid":
			if err := out.readUUID(i, b.payload); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (out *inspection) readUUID(index int, payload []byte) error {
	if len(payload) < 16 {
		return fmt.Errorf("JP2: short UUID box")
	}
	id, data := string(payload[:16]), payload[16:]
	p := textPacket{index: index, id: id, data: data}
	var standard string
	switch id {
	case exifUUID, adobeEXIFUUID:
		standard = "EXIF"
	case xmpUUID:
		standard = "XMP"
	case iptcUUID, adobeIPTCUUID:
		standard = "IPTC"
	case geoJP2UUID:
		standard = "GeoTIFF"
	default:
		standard = "UUID"
	}
	name := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	if err := out.addNative(metadata.NativeBlock{Standard: standard, Name: name, Source: "uuid", Data: data}); err != nil {
		return err
	}
	p.standard = standard
	var err error
	switch standard {
	case "EXIF":
		tiff := bytes.TrimPrefix(data, []byte(exifPrefix))
		p.fields, err = packet.ParseEXIF(tiff, len(tiff))
	case "XMP":
		if packet.WideXMP(data) {
			err = fmt.Errorf("%w: JP2 UTF-16/32 XMP is available as native data", metadata.ErrUnsupported)
		} else {
			p.fields, err = packet.ParseXMP(data, maxMetadata)
		}
	default:
		return nil
	}
	if err != nil {
		if !errors.Is(err, metadata.ErrUnsupported) {
			return fmt.Errorf("JP2 %s UUID: %w", standard, err)
		}
		p.opaque = true
		out.info.Warnings = append(out.info.Warnings, err.Error())
	}
	out.text = append(out.text, p)
	return nil
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return nil, err
	}
	out, err := d.inspect(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out.info.Native {
		out.info.Native[i].Data = bytes.Clone(out.info.Native[i].Data)
	}
	out.info.Fields = make(metadata.Fields)
	conflicts := make(map[metadata.Field]bool)
	for _, standard := range []string{"XMP", "EXIF"} {
		for _, p := range out.text {
			if p.standard != standard {
				continue
			}
			for field := range packet.XMPFieldOrder() {
				values := p.fields[field]
				if len(values) == 0 {
					continue
				}
				if previous, ok := out.info.Fields[field]; !ok {
					out.info.Fields[field] = values
				} else if !slices.Equal(previous, values) && !conflicts[field] {
					conflicts[field] = true
					out.info.Warnings = append(out.info.Warnings, fmt.Sprintf("JP2: conflicting %s packets; using the first packet in XMP, then EXIF order", field))
				}
			}
		}
	}
	return out.info.WithDetails(), nil
}
