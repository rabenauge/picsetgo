package netpbm

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// SampleEncodeOptions chooses a compatible sample layout, not a color conversion.
// Empty FormatID/ModeID and nil PFM options inherit the decoded source settings.
// For PHM input, explicitly select netpbm.pfm to export the float samples.
// The caller must keep source arrays/options immutable for the synchronous call.
type SampleEncodeOptions struct {
	FormatID string
	ModeID   string
	PFM      *SamplePFMEncodeOptions
}
type SamplePFMEncodeOptions struct {
	RowOrder    string
	ByteOrder   string
	ScaleFactor *float64
}

type samplePAMLayout struct {
	channels int
	tuple    string
}

var samplePAMLayouts = map[string]samplePAMLayout{
	"black-and-white": {1, "BLACKANDWHITE"}, "black-and-white-alpha": {2, "BLACKANDWHITE_ALPHA"},
	"grayscale": {1, "GRAYSCALE"}, "grayscale-alpha": {2, "GRAYSCALE_ALPHA"},
	"rgb": {3, "RGB"}, "rgb-alpha": {4, "RGB_ALPHA"},
}

type sampleEncoding struct {
	magic, tail, mode, rowOrder, byteOrder string
	comments                               bool
	maxval                                 int
	size                                   int64
}

func sampleValidation(message string) error { return sampleError("VALIDATION_FAILED", message) }
func sampleDigits(v uint16) int {
	switch {
	case v < 10:
		return 1
	case v < 100:
		return 2
	case v < 1000:
		return 3
	case v < 10000:
		return 4
	default:
		return 5
	}
}

// Matches JavaScript Number string formatting for finite PFM scale headers.
func sampleNumber(v float64) string {
	magnitude := math.Abs(v)
	if magnitude >= 1e-6 && magnitude < 1e21 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	text := strconv.FormatFloat(v, 'g', -1, 64)
	if i := strings.IndexByte(text, 'e'); i >= 0 {
		exponent, _ := strconv.Atoi(text[i+1:])
		sign := ""
		if exponent >= 0 {
			sign = "+"
		}
		return text[:i] + "e" + sign + strconv.Itoa(exponent)
	}
	return text
}
func prepareSampleEncoding(ctx context.Context, s *SampledImage, o SampleEncodeOptions) (p sampleEncoding, err error) {
	if s == nil {
		return p, sampleValidation("missing sample source")
	}
	h := s.Header
	if err = sampleGeometry(h); err != nil {
		return p, err
	}
	format, mode := o.FormatID, o.ModeID
	if format == "" {
		format = h.FormatID
	}
	if mode == "" {
		mode = h.ModeID
	}
	p.mode = mode
	channels := 0
	model := ""
	floating := format == "netpbm.pfm"
	switch format {
	case "netpbm.pbm":
		channels, model, p.maxval = 1, "black-and-white", 1
	case "netpbm.pgm":
		channels, model, p.maxval = 1, "grayscale", h.MaxSampleValue
	case "netpbm.ppm":
		channels, model, p.maxval = 3, "rgb", h.MaxSampleValue
	case "netpbm.pam":
		layout, ok := samplePAMLayouts[mode]
		if !ok {
			return p, sampleError("UNSUPPORTED_MODE", "unknown PAM channel layout")
		}
		channels, model, p.maxval = layout.channels, mode, h.MaxSampleValue
	case "netpbm.pfm":
		if mode != "grayscale" && mode != "rgb" {
			return p, sampleError("UNSUPPORTED_MODE", "unknown PFM mode")
		}
		channels, model = 1, mode
		if mode == "rgb" {
			channels = 3
		}
	default:
		return p, sampleError("UNSUPPORTED_FORMAT", "unknown sampled output format")
	}
	if h.Channels != channels || h.ChannelModel != model {
		return p, sampleValidation("incompatible sample channel layout")
	}
	// PBM 0 means white; PAM BLACKANDWHITE 0 means black. Encoding keeps
	// native samples unchanged, so callers must explicitly convert this layout.
	if model == "black-and-white" && (h.FormatID == "netpbm.pbm") != (format == "netpbm.pbm") {
		return p, sampleValidation("incompatible bilevel polarity; convert samples for the target format")
	}
	count := h.Width * h.Height * channels
	if floating {
		if !h.floating() || len(s.Floats) != count || h.ScaleFactor <= 0 || math.IsNaN(h.ScaleFactor) || math.IsInf(h.ScaleFactor, 0) {
			return p, sampleValidation("invalid Float32 source")
		}
		for i, v := range s.Floats {
			if i&4095 == 0 {
				if err = ctx.Err(); err != nil {
					return p, err
				}
			}
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return p, sampleValidation("PFM samples must be finite")
			}
		}
		scale := h.ScaleFactor
		p.rowOrder, p.byteOrder = s.RowOrder, h.ByteOrder
		if p.rowOrder == "" {
			p.rowOrder = "bottom-up"
		}
		if p.byteOrder == "" {
			p.byteOrder = "little-endian"
		}
		if o.PFM != nil {
			if o.PFM.RowOrder != "" {
				p.rowOrder = o.PFM.RowOrder
			}
			if o.PFM.ByteOrder != "" {
				p.byteOrder = o.PFM.ByteOrder
			}
			if o.PFM.ScaleFactor != nil {
				scale = *o.PFM.ScaleFactor
			}
		}
		if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) || (p.rowOrder != "bottom-up" && p.rowOrder != "top-down") || (p.byteOrder != "little-endian" && p.byteOrder != "big-endian") {
			return p, sampleError("INVALID_OPTION", "invalid PFM output options")
		}
		p.magic = "Pf"
		if channels == 3 {
			p.magic = "PF"
		}
		if p.byteOrder == "little-endian" {
			scale = -scale
		}
		p.tail = fmt.Sprintf("%d %d\n%s\n", h.Width, h.Height, sampleNumber(scale))
		p.size = int64(count) * 4
	} else {
		if h.SampleType != "uint" || len(s.Unsigned) != count || p.maxval < 1 || p.maxval > 65535 || (format == "netpbm.pam" && strings.HasPrefix(mode, "black-and-white") && p.maxval != 1) {
			return p, sampleValidation("invalid integer sample layout/range")
		}
		plain := mode == "plain"
		line := 0
		for i, v := range s.Unsigned {
			if i&4095 == 0 {
				if err = ctx.Err(); err != nil {
					return p, err
				}
			}
			if int(v) > p.maxval {
				return p, sampleValidation("sample exceeds maxval")
			}
			if plain {
				digits := sampleDigits(v)
				if line > 0 {
					p.size++
					if line+1+digits > 70 {
						line = 0
					} else {
						line++
					}
				}
				p.size += int64(digits)
				line += digits
				if (i+1)%(h.Width*channels) == 0 {
					p.size++
					line = 0
				}
			}
		}
		if format == "netpbm.pam" {
			p.magic = "P7"
			layout := samplePAMLayouts[mode]
			p.tail = fmt.Sprintf("WIDTH %d\nHEIGHT %d\nDEPTH %d\nMAXVAL %d\nTUPLTYPE %s\nENDHDR\n", h.Width, h.Height, channels, p.maxval, layout.tuple)
		} else {
			if mode != "plain" && mode != "raw" {
				return p, sampleError("UNSUPPORTED_MODE", "unknown PNM encoding mode")
			}
			kind := map[string]int{"netpbm.pbm": 1, "netpbm.pgm": 2, "netpbm.ppm": 3}[format]
			if mode == "raw" {
				kind += 3
			}
			p.magic = "P" + strconv.Itoa(kind)
			p.tail = fmt.Sprintf("%d %d\n", h.Width, h.Height)
			if format != "netpbm.pbm" {
				p.tail += strconv.Itoa(p.maxval) + "\n"
			}
		}
		if !plain {
			p.size = int64(count)
			if p.magic == "P4" {
				p.size = int64((h.Width+7)/8) * int64(h.Height)
			} else if p.maxval > 255 {
				p.size *= 2
			}
		}
		p.comments = true
		for i, c := range s.Comments {
			if i&4095 == 0 {
				if err = ctx.Err(); err != nil {
					return p, err
				}
			}
			if !utf8.ValidString(c) || strings.ContainsAny(c, "\r\n\x00") {
				return p, sampleValidation("comments must contain single-line strings")
			}
			p.size += 2
			for _, v := range c {
				// Serialization truncates UTF-16 units, so validate emitted bytes too.
				if v <= 0xffff {
					if !sampleCommentByteValid(byte(v)) {
						return p, sampleValidation("comment byte mapping contains CR/LF/NUL")
					}
					p.size++
				} else {
					a, b := utf16.EncodeRune(v)
					if !sampleCommentByteValid(byte(a)) || !sampleCommentByteValid(byte(b)) {
						return p, sampleValidation("comment byte mapping contains CR/LF/NUL")
					}
					p.size += 2
				}
			}
			if p.size > maxSampleInput {
				return p, sampleError("LIMIT_EXCEEDED", "sample output exceeds 64 MiB")
			}
		}
	}
	p.size += int64(len(p.magic) + 1 + len(p.tail))
	if p.size > maxSampleInput {
		return p, sampleError("LIMIT_EXCEEDED", "sample output exceeds 64 MiB")
	}
	return p, ctx.Err()
}

func sampleCommentByteValid(v byte) bool { return v != 0 && v != '\r' && v != '\n' }
