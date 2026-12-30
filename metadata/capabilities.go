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
	c.SupportsCustomFields = c.SupportsCustomFields || c.Fields[Custom].Set
	c.SupportedFields = slices.AppendSeq(make([]Field, 0, len(c.Fields)), maps.Keys(c.Fields))
	slices.Sort(c.SupportedFields)
	c.SupportedStandards = slices.Clone(c.SupportedStandards)
	c.FieldDefinitions = make(map[Field]FieldDefinition, len(c.Fields))
	constraints := c.FieldConstraints
	c.FieldConstraints = make(map[Field]FieldConstraints, len(c.Fields))
	c.CanWrite, c.CanAdd, c.CanRemove, c.SupportsMultipleValues = false, false, false, false
	for f, fc := range c.Fields {
		if d, ok := LookupField(f); ok {
			c.FieldDefinitions[f] = d
		}
		c.CanWrite = c.CanWrite || fc.Set
		c.CanAdd = c.CanAdd || fc.Add
		c.CanRemove = c.CanRemove || fc.Remove
		c.SupportsMultipleValues = c.SupportsMultipleValues || fc.Multiple
		rule, ok := constraints[f]
		if !ok {
			rule = constraint(c.Format, f)
		}
		if (c.Format == "gif" || c.Format == "png" || c.Format == "webp") && f != FrameDuration {
			rule.GlobalOnly = true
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
	switch f {
	case "iconType", "positionX", "positionY", "stackSize":
		return FieldConstraints{Type: "integer"}
	}
	if f == FrameDuration && (format == "gif" || format == "png" || format == "webp" || format == "ani" || format == "iff") {
		units := map[string]string{"gif": "10 ms ticks", "png": "16-bit numerator and denominator", "webp": "24-bit milliseconds", "iff": "positive 1/60 s ticks", "ani": "1/60 s ticks"}
		return FieldConstraints{Type: "duration", Unit: "ms", Syntax: "integer milliseconds or fraction in seconds (1/60s), " + units[format]}
	}
	if f == LoopCount && (format == "gif" || format == "png" || format == "webp") {
		return FieldConstraints{Type: "integer", GlobalOnly: true, Syntax: "total plays, 0 means infinite, maximum " + map[string]string{"gif": "65536", "png": "2147483647", "webp": "65535"}[format]}
	}
	v := FieldConstraints{Type: "text", Encoding: "UTF-8"}
	switch format {
	case "fits":
		if f == ExposureTime {
			return FieldConstraints{Type: "decimal", Unit: "seconds", Syntax: "non-negative seconds"}
		}
		v.Encoding = "printable ASCII"
		v.MaxBytes = 68
		v.Syntax = "one card, apostrophes count twice"
		if f == Comments {
			v.MaxBytes = 72
			v.Syntax = "one card"
		}
		return v
	case "tga":
		switch f {
		case PixelAspectRatio:
			return FieldConstraints{Type: "ratio", Syntax: "width:height, each 1..65535"}
		case Gamma:
			return FieldConstraints{Type: "rational", Syntax: "positive decimal or fraction, reduced numerator and denominator each 1..65535"}
		case SoftwareVersion:
			return FieldConstraints{Type: "text", Encoding: "ASCII", Syntax: "0.01..655.35 with two decimal places and optional letter"}
		}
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
		if f == PixelAspectRatio {
			return FieldConstraints{Type: "ratio", Syntax: "width:height, exact multiples of 1/64 from 16/64 through 270/64"}
		}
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
		if f != Comments && f != LicenseURL {
			v.Encoding = "ASCII"
		}
	case "png":
		if f == Gamma {
			return FieldConstraints{Type: "rational", Syntax: "positive file gamma, rounded to 0.00001..21474.83647"}
		}
		v.MaxBytes = 16 << 20
		if f == PixelAspectRatio || f == PixelsPerMeter {
			return FieldConstraints{Type: "ratio", Syntax: "X:Y, two positive uint32 values"}
		}
	}
	switch f {
	case FrameDuration:
		return FieldConstraints{Type: "duration", Unit: "ms"}
	case LoopCount:
		v.Type = "integer"
	case PixelAspectRatio, PixelsPerMeter:
		v.Type = "ratio"
	case Gamma:
		v.Type = "rational"
	case "sRGB":
		v.Type = "boolean"
	case DPI:
		if format == "dcx" {
			return FieldConstraints{Type: "integer", Unit: "pixels per inch", Syntax: "X or X:Y, each 1..65535"}
		}
		return FieldConstraints{Type: "decimal", Unit: "pixels per inch", Syntax: "positive X or X:Y, registry shorthand for xResolution, yResolution and resolutionUnit"}
	case Custom:
		v.Type = "key-value"
		v.Syntax = "name=value, nonblank name without controls or =, repeated names allowed"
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
	case DateCreated, DigitizationDate:
		v.Type, v.Syntax = "date", "YYYY-MM-DD"
	case TimeCreated, DigitizationTime:
		v.Type, v.Syntax = "time", "HH:MM:SS±HH:MM"
	case CountryCode:
		v.Syntax, v.MaxBytes = "three uppercase ASCII letters", 3
	case SubjectCode:
		v.Syntax, v.MaxBytes = "eight digits", 8
	case RightsMarked:
		v.Type, v.AllowedValues = "boolean", []string{"True", "False"}
	case Urgency:
		v.Type, v.Syntax = "integer", "0..9"
	case MetadataDate, CreatedAt, DigitizedAt:
		v.Type = "datetime"
		v.Syntax = "RFC 3339"
		if f == DigitizedAt {
			v.Syntax += " or YYYY:MM:DD HH:MM:SS"
		}
	case WhiteBalance, ExposureProgram, MeteringMode, FocalPlaneResolutionUnit:
		v.Type = "integer"
		switch f {
		case WhiteBalance:
			v.AllowedValues = []string{"0", "1"}
		case ExposureProgram:
			v.Syntax = "0..8"
		case MeteringMode:
			v.Syntax = "0..6 or 255"
		case FocalPlaneResolutionUnit:
			v.Syntax = "1..5"
		}
	case ISO, Orientation, Flash, ColorSpace, ResolutionUnit, FocalLength35mm:
		v.Type = "integer"
		v.Syntax = "1..65535"
		if f == FocalLength35mm {
			v.Unit = "mm"
		}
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
	case ExposureCompensation:
		v.Type, v.Unit, v.Syntax = "rational", "EV", "signed decimal or numerator/denominator"
	case FocusDistance:
		v.Type, v.Unit, v.Syntax = "rational", "meters", "positive decimal, numerator/denominator or infinity"
	case ExposureTime, FNumber, FocalLength, XResolution, YResolution, FocalPlaneXResolution, FocalPlaneYResolution:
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
	case GPSDateStamp:
		v.Type, v.Syntax = "date", "YYYY:MM:DD (UTC)"
	case GPSTimeStamp:
		v.Type, v.Syntax = "time", "HH:MM:SS with optional fractional seconds (UTC)"
	case GPSSpeedRef:
		v.AllowedValues = []string{"K", "M", "N"}
	case DigitalZoomRatio, GPSSpeed:
		v.Type, v.Syntax = "rational", "nonnegative decimal or numerator/denominator"
	case LensSpecification:
		v.Type, v.Syntax = "rational", "four space-separated unsigned fractions"
	case SubSecTime, SubSecTimeOriginal, SubSecTimeDigitized:
		v.Syntax = "fractional second digits, including leading zeros"
	case LightSource:
		v.Type, v.Syntax = "integer", "0..65535"
	case SceneCaptureType:
		v.Type, v.Syntax = "integer", "0..3"
	case Contrast, Saturation, Sharpness, ExposureMode:
		v.Type, v.Syntax = "integer", "0..2"
	case OffsetTimeOriginal, OffsetTime, OffsetTimeDigitized:
		v.Type = "offset"
		v.Syntax = "±HH:MM, up to 14:00"
	}
	return v
}
