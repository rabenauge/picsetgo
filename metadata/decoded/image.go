package decoded

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/fitsinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/netpbminfo"
	"github.com/rabenauge/picsetgo/metadata/internal/pcxinfo"
	"github.com/rabenauge/picsetgo/metadata/jpegls"
	"github.com/rabenauge/picsetgo/metadata/pxr"
	"github.com/rabenauge/picsetgo/metadata/sct"
	"github.com/rabenauge/picsetgo/metadata/ser"
	"github.com/rabenauge/picsetgo/metadata/xisf"
)

// FromImage snapshots the public metadata of an already decoded image.
// DecoderFields and Hardware.Fields use the same JSON representation as the
// decoder's public maps. IFF text exposed by the decoder is carried separately
// as native bytes, including text that cannot be represented as UTF-8.
// The decoder can have discarded chunks or collapsed repeated properties.
// This view does not reconstruct the original container.
func FromImage(img *picsetgo.Image) (*metadata.Metadata, error) {
	if img == nil {
		return nil, errors.New("metadata: missing decoded image")
	}
	b := img.Bounds()
	m := &metadata.Metadata{
		Format: img.Format, Width: b.Dx(), Height: b.Dy(),
		Warnings: slices.Clone(img.Warnings),
	}
	if w, ok := img.Meta["width"].(int); ok && w > 0 {
		m.Width = w
	}
	if h, ok := img.Meta["height"].(int); ok && h > 0 {
		m.Height = h
	}

	fields := img.Meta
	switch img.Format {
	case "jpegls":
		if v, ok := fields["jpegls"].(jpegls.Header); ok {
			jpegls.Apply(m, v)
		}
	case "sct":
		if v, ok := fields["sct"].(sct.Header); ok {
			sct.Apply(m, v)
		}
	case "pxr":
		if v, ok := fields["pxr"].(metadata.PXRMetadata); ok {
			pxr.Apply(m, v)
		}
	case "ser":
		if v, ok := fields["ser"].(metadata.SERMetadata); ok {
			ser.Apply(m, v)
		}
	case "xisf":
		if v, ok := fields["xisf"].(metadata.XISFMetadata); ok {
			xisf.Apply(m, v)
		}
	case "fits":
		if h, ok := fields["fits"].(fits.Info); ok && len(h.Axes) >= 2 {
			fitsinfo.Apply(m, h.Clone())
		}
	case "mpo", "tiff":
		if index, ok := fields["pageIndex"].(int); ok {
			if count, _ := fields["pageCount"].(int); index >= 0 && index < count {
				m.PageIndex, m.PageCount = &index, count
			}
		}
		m.Variant, _ = fields["variant"].(string)
		if img.Format == "tiff" && m.Variant == "BigTIFF" {
			order, _ := fields["byteOrder"].(string)
			m.Technical = &metadata.TechnicalMetadata{FormatVersion: "43", ByteOrder: order}
		}
		if mp, ok := fields["mpf"].(metadata.MPImage); img.Format == "mpo" && ok {
			m.MPF = &mp
		}
	case "jpeg":
		if g, ok := fields["gainMap"].(metadata.GainMapMetadata); ok {
			m.Variant = "Ultra HDR"
			m.HDR = &metadata.HDRMetadata{IsHDR: new(true), GainMap: &g}
		}
	case "phm", "pfm":
		m.Variant, _ = fields["variant"].(string)
		order, _ := fields["byteOrder"].(string)
		scale, _ := fields["scaleFactor"].(float64)
		netpbminfo.FloatMap(m, order, scale)
		if fields["preview"] == "reinhard-srgb" {
			m.HDR.ToneMapping = "Reinhard"
		}
		comments, _ := fields["comments"].([]string)
		netpbminfo.Comments(m, comments)
	case "dcx", "pcx":
		if img.Format == "dcx" {
			index, ok := fields["pageIndex"].(int)
			count, _ := fields["pageCount"].(int)
			if ok && index >= 0 && index < count {
				m.PageIndex, m.PageCount = &index, count
			}
			m.Variant = "PCX"
		}
		version, _ := fields["version"].(int)
		bits, _ := fields["bitsPerPixel"].(int)
		planes, _ := fields["planes"].(int)
		x, _ := fields["xResolution"].(int)
		y, _ := fields["yResolution"].(int)
		pcxinfo.Fill(m, version, bits, planes, x, y)
	case "pbm":
		// NetPBM also reports "pbm". Its decoder records type="pbm".
		if img.Meta["type"] == "pbm" {
			break
		}
		fallthrough
	case "ilbm", "acbm", "anim", "rgb8", "rgbn", "deep":
		fields = maps.Clone(fields)
		extractIFFText(m, fields)
		mime := "image/x-ilbm"
		if img.Format == "rgb8" || img.Format == "rgbn" || img.Format == "deep" {
			mime = "image/x-iff"
		} else if img.Format == "anim" {
			mime = "video/x-anim"
		}
		m.Technical = &metadata.TechnicalMetadata{MIMEType: mime, ByteOrder: "big"}
		x, _ := fields["xAspect"].(int)
		y, _ := fields["yAspect"].(int)
		if x > 0 && x <= 255 && y > 0 && y <= 255 {
			if m.Fields == nil {
				m.Fields = metadata.Fields{}
			}
			m.Fields[metadata.PixelAspectRatio] = []string{fmt.Sprintf("%d:%d", x, y)}
		}
	case "astc", "basis", "bclim", "bflim", "gtx", "xtx", "txtr", "blp", "bntx", "bti", "ctpk", "dds", "gim", "gnf", "gvr", "gxt", "ktx1", "ktx2", "pkm", "pvr", "tex0", "tim", "tim2", "tpl", "vtf", "xvr":
		readTexture(m, fields)
	case "openexr", "radiance", "jpegxr", "jpegxl":
		readSampleInfo(m, fields)
	case "psd", "psb":
		if profile, ok := fields["iccProfile"].([]byte); ok {
			m.Color = &metadata.ColorMetadata{ICCProfile: slices.Clone(profile)}
		}
		m.Technical = &metadata.TechnicalMetadata{}
		m.Technical.BitDepth, _ = fields["bitDepth"].(int)
		x, _ := fields["dpiX"].(float64)
		y, _ := fields["dpiY"].(float64)
		if x > 0 && y > 0 && x < 65536 && y < 65536 {
			m.Technical.XResolution, m.Technical.YResolution, m.Technical.ResolutionUnit = &x, &y, 2
		}
	}

	if err := readPlayback(m, img); err != nil {
		return nil, err
	}
	var err error
	if m.DecoderFields, err = marshalFields(fields); err != nil {
		return nil, fmt.Errorf("metadata: decoded %s fields: %w", img.Format, err)
	}
	if img.Hardware != nil {
		hw, err := marshalFields(img.Hardware.Fields())
		if err != nil {
			return nil, fmt.Errorf("metadata: hardware fields: %w", err)
		}
		m.Hardware = &metadata.HardwareMetadata{System: img.Hardware.SystemName(), Fields: hw}
	}
	m.FieldSources.Record("decoder", img.Format, m.Fields)
	return m.WithDetails(), nil
}

func marshalFields(fields map[string]any) (json.RawMessage, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	return json.Marshal(fields)
}

func extractIFFText(m *metadata.Metadata, fields map[string]any) {
	for _, prop := range []struct {
		key, chunk string
		field      metadata.Field
	}{
		{"title", "NAME", metadata.Title},
		{"author", "AUTH", metadata.Authors},
		{"copyright", "(c) ", metadata.Copyright},
		{"annotations", "ANNO", metadata.Comments},
	} {
		var values []string
		if prop.field == metadata.Comments {
			values, _ = fields[prop.key].([]string)
		} else if v, ok := fields[prop.key].(string); ok {
			values = []string{v}
		}
		if len(values) == 0 {
			continue
		}
		delete(fields, prop.key)
		valid := true
		for _, v := range values {
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "IFF", Name: prop.chunk, Data: []byte(v)})
			if !utf8.ValidString(v) {
				valid = false
			}
		}
		if !valid {
			m.Warnings = append(m.Warnings, fmt.Sprintf("IFF %q contains non-UTF-8 text; original bytes are available in native metadata", prop.chunk))
			continue
		}
		if m.Fields == nil {
			m.Fields = make(metadata.Fields)
		}
		normalized := slices.Clone(values)
		if m.Format == "rgb8" || m.Format == "rgbn" || m.Format == "deep" {
			for i, v := range normalized {
				normalized[i] = strings.TrimRight(v, "\x00")
			}
		}
		m.Fields[prop.field] = normalized
	}
}
