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
)

// Adapter reads Camera RAW capture fields and stored-preview information.
// It uses the same content detection and work limits as the RAW importer.
type Adapter struct {
	Family string // Optional family hint, for example "3fr".
}

func (Adapter) Capabilities() metadata.Capabilities {
	fields := metadata.RawCameraFields()
	return metadata.Capabilities{Format: "cameraraw", SupportedStandards: []string{"RAW", "EXIF", "XMP", "IPTC", "ICC"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, Fields: fields}.Describe()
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
		Native: inspection.Native, Warnings: inspection.Warnings,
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
	m.Fields = metadata.CaptureFields(m.Camera)
	if m.Fields == nil {
		m.Fields = metadata.Fields{}
	}
	for _, f := range []metadata.Field{metadata.Orientation, metadata.ColorSpace, metadata.ResolutionUnit, metadata.XResolution, metadata.YResolution} {
		if v, ok := fields[string(f)]; ok {
			m.Fields[f] = []string{fmt.Sprint(v)}
		}
	}
	m.DecoderFields, err = json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("camera RAW metadata: %w", err)
	}
	return m.WithDetails(), ctx.Err()
}
