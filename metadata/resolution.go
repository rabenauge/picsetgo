package metadata

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
)

const metersPerInch = 0.0254

// Use the exact ratio 254/10000 so only the final division rounds.
func dpiFromPPM(x, y uint32) *Resolution {
	return &Resolution{float64(x) * 254 / 10000, float64(y) * 254 / 10000}
}

func (t *TechnicalMetadata) physicalDetails(f Fields) {
	if t.XResolution != nil && t.YResolution != nil {
		x, y := *t.XResolution, *t.YResolution
		if x > 0 && y > 0 && x <= math.MaxUint32 && y <= math.MaxUint32 && !math.IsInf(y/x, 0) {
			t.PixelAspectRatio = new(y / x)
			switch t.ResolutionUnit {
			case 2:
				t.DPI = &Resolution{x, y}
			case 3:
				t.DPI = &Resolution{x * 2.54, y * 2.54}
			}
		}
	}
	if v := f[PixelsPerMeter]; len(v) == 1 {
		if x, y, ok := dimensions.Parse(v[0], 32); ok {
			// Preserve the more precise EXIF/XMP numbers when pHYs is their
			// nearest integer representation. Otherwise prefer the native density.
			if t.DPI == nil || !t.DPI.matches(x, y) {
				t.DPI = dpiFromPPM(x, y)
				t.PixelAspectRatio = new(float64(y) / float64(x))
			}
		}
	}
	if v := f[PixelAspectRatio]; len(v) == 1 {
		if x, y, ok := dimensions.Parse(v[0], 32); ok {
			t.PixelAspectRatio = new(float64(x) / float64(y))
		}
	}
}

func (r Resolution) matches(x, y uint32) bool {
	return math.Round(r.X/metersPerInch) == float64(x) && math.Round(r.Y/metersPerInch) == float64(y)
}

// PrintResolution converts a complete set of XResolution, YResolution and
// ResolutionUnit fields to DPI. It returns nil for unknown or relative units.
// Metadata.Technical.DPI also considers native declarations such as PNG pHYs.
func (f Fields) PrintResolution() *Resolution {
	if len(f[XResolution]) != 1 || len(f[YResolution]) != 1 || len(f[ResolutionUnit]) != 1 {
		return nil
	}
	x, xok := Number(f[XResolution][0])
	y, yok := Number(f[YResolution][0])
	if !xok || !yok {
		return nil
	}
	unit, _ := strconv.Atoi(f[ResolutionUnit][0])
	t := TechnicalMetadata{XResolution: &x, YResolution: &y, ResolutionUnit: unit}
	t.physicalDetails(nil)
	return t.DPI
}

// Group a complete resolution when changing density representations. Never
// let an unselected pHYs value override explicitly chosen EXIF axes or vice versa.
func (o ConversionOptions) transferDPI(src *Metadata, dst Capabilities) (*Resolution, bool) {
	explicit := slices.Contains(o.Fields, DPI)
	if !explicit && !dst.Fields[DPI].Set {
		return nil, false
	}
	f := src.Fields
	usePPM := (explicit || o.selects(PixelsPerMeter)) && len(f[PixelsPerMeter]) == 1
	useAxes := explicit || o.selects(XResolution) && o.selects(YResolution) && o.selects(ResolutionUnit)
	// Privacy selects density, not the individual EXIF tags. Use their
	// precision only when both axes round to the selected native density.
	if o.Policy == PolicyPrivacy && usePPM && len(f[PixelAspectRatio]) == 0 {
		if x, y, ok := dimensions.Parse(f[PixelsPerMeter][0], 32); ok {
			if axes := f.PrintResolution(); axes != nil && axes.matches(x, y) {
				return axes, false
			}
		}
	}
	if !explicit {
		if dst.Format == "png" {
			if usePPM || !useAxes || len(f[PixelAspectRatio]) != 0 {
				return nil, false
			}
		} else if !usePPM {
			return nil, false
		}
	}
	var axes *Resolution
	if useAxes {
		axes = f.PrintResolution()
	}
	if usePPM {
		if x, y, ok := dimensions.Parse(f[PixelsPerMeter][0], 32); ok {
			if axes != nil && axes.matches(x, y) {
				return axes, false
			}
			return dpiFromPPM(x, y), axes != nil
		}
		return nil, false
	}
	if explicit && axes == nil && src.Technical != nil {
		return src.Technical.DPI, false
	}
	return axes, false
}

// Expand only at the registry boundary. The adapter receives an ordinary
// patch and checks the complete set of native changes before any output.
func expandDPI(format string, p Patch) (Patch, error) {
	var out Patch
	for i, c := range p {
		if c.Field != DPI {
			if out != nil {
				out = append(out, c)
			}
			continue
		}
		if out == nil {
			out = append(make(Patch, 0, len(p)), p[:i]...)
		}
		var x, y, ppm string
		if c.Op == Set {
			var pair bool
			x, y, pair = strings.Cut(c.Values[0], ":")
			if !pair {
				y = x
			}
			a, okX := Number(x)
			b, okY := Number(y)
			if !okX || !okY || a <= 0 || b <= 0 || a > math.MaxUint32 || b > math.MaxUint32 || strings.Contains(c.Values[0], "/") {
				return nil, fmt.Errorf("%w: dpi requires positive decimal X or X:Y", ErrInvalidPatch)
			}
			if format == "png" {
				u, v := math.Round(a/metersPerInch), math.Round(b/metersPerInch)
				if u < 1 || v < 1 || u > math.MaxInt32 || v > math.MaxInt32 {
					return nil, fmt.Errorf("%w: dpi outside PNG density range", ErrInvalidPatch)
				}
				ppm = strconv.FormatUint(uint64(u), 10) + ":" + strconv.FormatUint(uint64(v), 10)
			}
		}
		add := func(f Field, s string) {
			change := Change{Field: f, Op: c.Op, Frame: c.Frame}
			if c.Op == Set {
				change.Values = []string{s}
			}
			out = append(out, change)
		}
		add(XResolution, x)
		add(YResolution, y)
		add(ResolutionUnit, "2")
		if format == "png" {
			add(PixelsPerMeter, ppm)
		}
	}
	if out == nil {
		return p, nil
	}
	return out, nil
}
