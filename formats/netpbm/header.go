package netpbm

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

func readPNMHeader(kind byte, token func() (string, error), strict bool) (SampleHeader, error) {
	h := SampleHeader{magic: string([]byte{'P', kind}), Channels: 1}
	var err error
	h.Width, err = readHeaderNumber(token, strict)
	if err != nil {
		return h, headerError("read NetPBM width", err, strict)
	}
	h.Height, err = readHeaderNumber(token, strict)
	if err != nil {
		return h, headerError("read NetPBM height", err, strict)
	}

	if floatMagic(kind) {
		h.FormatID, h.SampleType = "netpbm.pfm", "float32"
		if kind == 'H' || kind == 'h' {
			h.FormatID, h.SampleType = "netpbm.phm", "float16"
		}
		h.ModeID = "grayscale"
		if kind == 'F' || kind == 'H' {
			h.ModeID, h.Channels = "rgb", 3
		}
		h.ChannelModel = h.ModeID
		t, err := token()
		if err != nil {
			return h, err
		}
		scale, err := strconv.ParseFloat(t, 64)
		if err != nil || !validSampleFloat(t) || scale == 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
			return h, invalidSample(h.floatName() + " scale must be finite and nonzero")
		}
		h.ScaleFactor, h.ByteOrder = math.Abs(scale), "big-endian"
		if scale < 0 {
			h.ByteOrder = "little-endian"
		}
		return h, nil
	}

	h.SampleType, h.ModeID = "uint", "plain"
	if kind >= '4' {
		h.ModeID = "raw"
	}
	family := (kind - '1') % 3
	h.ChannelModel = [...]string{"black-and-white", "grayscale", "rgb"}[family]
	h.FormatID = [...]string{"netpbm.pbm", "netpbm.pgm", "netpbm.ppm"}[family]
	if family == 2 {
		h.Channels = 3
	}
	h.MaxSampleValue = 1
	if family != 0 {
		h.MaxSampleValue, err = readHeaderNumber(token, strict)
		if err != nil {
			return h, headerError("read NetPBM maxval", err, strict)
		}
		if h.MaxSampleValue > 65535 {
			return h, invalidSample("maxval exceeds 65535")
		}
	}
	return h, nil
}

func headerError(field string, err error, strict bool) error {
	if strict {
		return err
	}
	return fmt.Errorf("%s: %w", field, err)
}

func parseHeaderNumber(token string, strict bool) (int, error) {
	if strict {
		return unsignedSample(token, false)
	}
	n, err := strconv.Atoi(token)
	if err != nil {
		return 0, err
	}
	if n < 1 {
		return 0, invalidSample("expected a positive header number")
	}
	return n, nil
}

func readHeaderNumber(token func() (string, error), strict bool) (int, error) {
	value, err := token()
	if err != nil {
		return 0, err
	}
	return parseHeaderNumber(value, strict)
}

var pamTuples = map[string]struct {
	model    string
	channels int
}{
	"BLACKANDWHITE":       {"black-and-white", 1},
	"BLACKANDWHITE_ALPHA": {"black-and-white-alpha", 2},
	"GRAYSCALE":           {"grayscale", 1},
	"GRAYSCALE_ALPHA":     {"grayscale-alpha", 2},
	"RGB":                 {"rgb", 3},
	"RGB_ALPHA":           {"rgb-alpha", 4},
}

// The sample API requires standard tuple and field names. The general import
// still accepts case-insensitive keys, absent tuple names and unknown fields.
func readPAMHeader(line func() (string, error), comment func(string), strict bool) (SampleHeader, error) {
	h := SampleHeader{FormatID: "netpbm.pam", SampleType: "uint", magic: "P7"}
	values := make(map[string]string, 4)
	for {
		raw, err := line()
		if err != nil {
			return h, headerError("read PAM header", err, strict)
		}
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if s[0] == '#' {
			if comment != nil {
				comment(raw)
			}
			continue
		}
		if s == "ENDHDR" {
			break
		}
		i := strings.IndexFunc(s, unicode.IsSpace)
		if i < 0 {
			return h, invalidSample("invalid PAM header line")
		}
		key, value := s[:i], strings.TrimSpace(s[i:])
		if !strict {
			key = strings.ToUpper(key)
		}
		switch key {
		case "WIDTH", "HEIGHT", "DEPTH", "MAXVAL":
			if _, exists := values[key]; exists {
				return h, invalidSample("duplicate PAM header " + key)
			}
			values[key] = value
		case "TUPLTYPE":
			if !strict {
				h.pamTuple = strings.ToUpper(strings.Join(strings.Fields(value), " "))
			} else if len(value) > 64 || len(h.pamTuple)+len(value) > 64 {
				h.pamTuple = "unsupported tuple"
			} else if h.pamTuple == "" {
				h.pamTuple = value
			} else {
				h.pamTuple += " " + value
			}
		default:
			if strict {
				return h, invalidSample("unknown PAM field")
			}
		}
	}

	var err error
	for _, field := range []struct {
		key  string
		dest *int
	}{
		{"WIDTH", &h.Width}, {"HEIGHT", &h.Height},
		{"DEPTH", &h.Channels}, {"MAXVAL", &h.MaxSampleValue},
	} {
		*field.dest, err = parseHeaderNumber(values[field.key], strict)
		if err != nil {
			return h, headerError("invalid or missing PAM "+field.key, err, strict)
		}
	}
	if h.MaxSampleValue > 65535 {
		return h, invalidSample("PAM maxval exceeds 65535")
	}
	if !strict {
		if h.Channels > 4 {
			return h, fmt.Errorf("unsupported PAM depth %d", h.Channels)
		}
		if h.pamTuple == "" {
			h.pamTuple = [...]string{"GRAYSCALE", "GRAYSCALE_ALPHA", "RGB", "RGB_ALPHA"}[h.Channels-1]
		}
	}
	layout, known := pamTuples[h.pamTuple]
	if !known && strict {
		return h, sampleError("UNSUPPORTED_MODE", "unsupported PAM tuple type")
	}
	if known && (h.Channels != layout.channels || (strings.HasPrefix(layout.model, "black-and-white") && h.MaxSampleValue != 1)) {
		return h, invalidSample("PAM tuple depth/maxval mismatch")
	}
	h.ChannelModel, h.ModeID = layout.model, layout.model
	return h, nil
}
