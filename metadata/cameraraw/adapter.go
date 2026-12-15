// Package cameraraw inspects camera RAW files under the read-only registry
// key "cameraraw". [Adapter] reports available capture settings, sensor
// information, embedded previews and native metadata without developing
// sensor data or decoding preview pixels. Set Family on the adapter to
// supply a family hint when needed.
package cameraraw

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	raw "github.com/rabenauge/picsetgo/formats/cameraraw"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

// Adapter reads Camera RAW capture fields, EXIF and XMP comments,
// XMP rights statements and stored-preview information.
// It uses the same content detection and work limits as the RAW importer.
type Adapter struct {
	Family string // Optional family hint, for example "3fr".
}

func supportedFields() map[metadata.Field]metadata.FieldCapabilities {
	fields := metadata.RawCameraFields()
	fields[metadata.Comments] = metadata.FieldCapabilities{Read: true}
	fields[metadata.LicenseURL] = metadata.FieldCapabilities{Read: true}
	return fields
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "cameraraw", SupportedStandards: []string{"RAW", "EXIF", "XMP", "IPTC", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, Fields: supportedFields()}.Describe()
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	inspection, err := raw.InspectMetadata(ctx, src, a.Family)
	if err != nil {
		return nil, err
	}
	fields := inspection.Fields
	variant, _ := fields["rawFormat"].(string)
	w, _ := fields["sensorWidth"].(int)
	h, _ := fields["sensorHeight"].(int)
	m := &metadata.Metadata{
		Format: "cameraraw", Variant: variant, Width: w, Height: h,
		Camera: inspection.Camera, Previews: inspection.Previews,
		Native: inspection.Native, Warnings: inspection.Warnings, FieldSources: inspection.FieldSources,
	}
	tech := &metadata.TechnicalMetadata{}
	tech.ByteOrder, _ = fields["sensorByteOrder"].(string)
	tech.ColorModel, _ = fields["sensorColorModel"].(string)
	depth, _ := fields["sensorBitDepth"].(int)
	channels, _ := fields["sensorChannels"].(int)
	tech.SetChannels(channels, depth)
	if v, ok := fields["sensorCompression"].(int); ok {
		tech.Compression = map[int]string{1: "None", 5: "LZW", 7: "JPEG", 8: "DEFLATE", 34713: "Nikon NEF"}[v]
	}
	m.Technical = tech
	m.Fields = inspection.NormalizedFields()
	// Supplement native TIFF fields from the container, then previews in
	// preference order. Keep timestamps and their offsets from one source.
	allowed := supportedFields()
	for i, block := range inspection.Native {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var extra metadata.Fields
		switch block.Standard {
		case "XMP":
			extra, err = packet.ParseXMP(block.Data, len(block.Data))
		case "IPTC":
			extra, err = packet.ParseIIM(block.Data, len(block.Data))
		default:
			continue
		}
		if err != nil {
			continue // Opaque packets remain available in Native.
		}
		for f := range extra {
			if !allowed[f].Read {
				delete(extra, f)
			}
		}
		m.FieldSources.RecordBlock(i, block, extra)
		for f, v := range extra {
			if f == metadata.DateTimeOriginal || f == metadata.OffsetTimeOriginal {
				continue
			}
			if len(m.Fields[f]) == 0 && len(v) > 0 {
				m.Fields[f] = v
			}
		}
		if len(m.Fields[metadata.DateTimeOriginal]) == 0 && len(extra[metadata.DateTimeOriginal]) > 0 {
			m.Fields[metadata.DateTimeOriginal] = extra[metadata.DateTimeOriginal]
			delete(m.Fields, metadata.OffsetTimeOriginal)
			if zone := extra[metadata.OffsetTimeOriginal]; len(zone) > 0 {
				m.Fields[metadata.OffsetTimeOriginal] = zone
			}
		}
	}
	m.DecoderFields, err = json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("camera RAW metadata: %w", err)
	}
	return m.WithDetails(), ctx.Err()
}
