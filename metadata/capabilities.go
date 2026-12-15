package metadata

import (
	"maps"
	"slices"
)

// FieldConstraints describes a single value. Zero limits are unspecified.
// File-specific constraints are still checked when writing.
type FieldConstraints struct {
	Type          string   `json:"type"`
	Encoding      string   `json:"encoding,omitempty"`
	MaxBytes      int      `json:"maxBytes,omitempty"`
	MaxValues     int      `json:"maxValues,omitempty"`
	AllowedValues []string `json:"allowedValues,omitempty"`
	Syntax        string   `json:"syntax,omitempty"`
	Unit          string   `json:"unit,omitempty"`
	GlobalOnly    bool     `json:"globalOnly,omitempty"`
}

// Formats returns the registered adapter keys in lexical order.
func (r *Registry) Formats() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Sorted(maps.Keys(r.formats))
}

// Describe derives aggregate operations and returns independent field lists.
// Adapters may supply additional constraints for vendor-specific keys.
func (c Capabilities) Describe() Capabilities {
	c.Fields = maps.Clone(c.Fields)
	if c.Fields == nil {
		c.Fields = map[Field]FieldCapabilities{}
	}
	c.SupportedFields = slices.AppendSeq(make([]Field, 0, len(c.Fields)), maps.Keys(c.Fields))
	slices.Sort(c.SupportedFields)
	c.SupportedStandards = slices.Clone(c.SupportedStandards)
	constraints := c.FieldConstraints
	c.FieldConstraints = make(map[Field]FieldConstraints, len(c.Fields))
	c.CanWrite, c.CanAdd, c.CanRemove, c.SupportsMultipleValues = false, false, false, false
	for f, fc := range c.Fields {
		c.CanWrite = c.CanWrite || fc.Set
		c.CanAdd = c.CanAdd || fc.Add
		c.CanRemove = c.CanRemove || fc.Remove
		c.SupportsMultipleValues = c.SupportsMultipleValues || fc.Multiple
		rule, ok := constraints[f]
		if !ok {
			rule = constraint(c.Format, f)
		}
		if !fc.Multiple {
			rule.MaxValues = 1
		}
		rule.AllowedValues = slices.Clone(rule.AllowedValues)
		c.FieldConstraints[f] = rule
	}
	return c
}

func constraint(format string, f Field) FieldConstraints {
	v := FieldConstraints{Type: "text", Encoding: "UTF-8"}
	switch format {
	case "tga":
		v.Encoding = "printable ASCII"
		v.MaxBytes = 40
		if f == Comments {
			v.MaxBytes = 80
			v.MaxValues = 4
		}
		v.Syntax = "nonblank last row"
	case "iff":
		v.Encoding = "printable ASCII or LF"
		if f != Comments {
			v.MaxBytes = 255
		}
		if f == PixelAspectRatio {
			return FieldConstraints{Type: "ratio", Syntax: "width:height, each 1..255", GlobalOnly: true}
		}
	case "dds":
		v.Encoding = "ASCII"
		if f == "sRGB" {
			v.Type = "boolean"
			v.AllowedValues = []string{"true", "false"}
		} else {
			v.AllowedValues = []string{"Unknown", "Straight", "Premultiplied", "Opaque", "Custom"}
		}
	case "ktx1", "ktx2":
		v.Encoding = "UTF-8 without BOM or NUL"
		if f == Software {
			v.Syntax = "nonblank tool name"
		}
		if f == Orientation {
			v.Syntax = "1..3 axes [rl][du][oi]"
			if format == "ktx1" {
				v.Syntax = "S=[rl],T=[du],R=[oi] in axis order"
			}
		}
		if f == "swizzle" {
			v.Syntax = "four channels from rgba01"
		}
		return v
	case "gif":
		v.Encoding = "printable ASCII, tab, CR or LF"
		v.MaxBytes = 16 << 20
	case "radiance":
		v.Encoding = "printable ASCII or tab"
		v.MaxBytes = 2043
	case "jpeg":
		v.MaxBytes = 65533
	case "openexr":
		v.Encoding = "UTF-8 without NUL"
		v.MaxBytes = (16 << 20) - len(f) - 12
	case "cameraraw":
		v.Encoding = "ASCII"
	case "png":
		v.MaxBytes = 16 << 20
		if f == PixelAspectRatio || f == PixelsPerMeter {
			return FieldConstraints{Type: "ratio", Syntax: "X:Y, two positive uint32 values"}
		}
	}
	switch f {
	case Rating:
		v.Type = "decimal"
		v.Syntax = "-1 or 0..5"
	case CategoryCode:
		v.Encoding = "printable ASCII"
		v.MaxBytes = 3
		v.Syntax = "1..3 characters"
	case CopyrightYear:
		v.Type = "integer"
		v.Syntax = "YYYY, 0001..9999"
		v.MaxBytes = 4
	case Language:
		v.Syntax = "hyphen-separated language subtags"
		v.MaxBytes = 255
	case CreatedAt, DigitizedAt:
		v.Type = "datetime"
		v.Syntax = "RFC 3339"
	case ISO, Orientation, Flash, ColorSpace, ResolutionUnit:
		v.Type = "integer"
		v.Syntax = "1..65535"
		if f == Flash {
			v.Syntax = "0..127 EXIF bit mask"
		}
		if f == Orientation {
			v.Syntax = "1..8"
		}
		if f == ResolutionUnit {
			v.Syntax = "1..3"
			v.AllowedValues = []string{"1", "2", "3"}
		}
	case GPSLatitude, GPSLongitude, GPSDirection, GPSAltitude:
		v.Type = "decimal"
		v.Unit = "degrees"
		switch f {
		case GPSLatitude:
			v.Syntax = "-90..90"
		case GPSLongitude:
			v.Syntax = "-180..180"
		case GPSDirection:
			v.Syntax = "0 <= angle < 360"
		case GPSAltitude:
			v.Unit = "meters"
			v.Syntax = "-4294967295..4294967295"
		}
	case GPSDirectionRef:
		v.AllowedValues = []string{"T", "M"}
	case ExposureTime, FNumber, FocalLength, XResolution, YResolution:
		v.Type = "rational"
		v.Syntax = "positive decimal or numerator/denominator"
		if f == FocalLength {
			v.Unit = "mm"
		} else if f == ExposureTime {
			v.Unit = "seconds"
		}
	case DateTimeOriginal, ModifiedAt:
		v.Type = "datetime"
		v.Syntax = "YYYY:MM:DD HH:MM:SS"
	case OffsetTimeOriginal:
		v.Type = "offset"
		v.Syntax = "±HH:MM, up to 14:00"
	}
	return v
}
