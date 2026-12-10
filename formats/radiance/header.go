package radiance

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/radiancefmt"
)

const (
	radianceMagic = radiancefmt.Magic
	rgbeFormat    = radiancefmt.RGBE
	xyzeFormat    = radiancefmt.XYZE
)

type header struct {
	radiancefmt.Header
	exposure, pixelAspect float64
	correction            [3]float64
	primaries             chromaticities
	hasPrimaries          bool
	rgbToXYZ              matrix
}

func defaultHeader(encoding string) header {
	return header{
		Header: radiancefmt.Header{Encoding: encoding}, exposure: 1, pixelAspect: 1,
		correction: [3]float64{1, 1, 1}, primaries: radiancePrimaries, rgbToXYZ: radianceToXYZ,
	}
}

func readHeader(r io.Reader) (header, error) {
	if r == nil {
		return header{}, errors.New("radiance: nil reader")
	}
	h := defaultHeader(rgbeFormat)
	input := bufio.NewReader(io.LimitReader(r, radiancefmt.MaxHeaderBytes))
	layout, err := radiancefmt.ReadHeader(input, func(kind radiancefmt.LineKind, raw string) error {
		if kind == radiancefmt.RecordLine {
			return h.readColorMetadata(strings.TrimSpace(raw))
		}
		return nil
	})
	if err != nil {
		return header{}, err
	}
	h.Header = layout
	return h, nil
}

func (h *header) readColorMetadata(line string) error {
	key, value, _ := strings.Cut(line, "=")
	value = strings.TrimSpace(value)
	switch key {
	case "EXPOSURE":
		if err := multiplyHeaderValue(&h.exposure, value); err != nil {
			return fmt.Errorf("radiance: EXPOSURE: %w", err)
		}
	case "PIXASPECT":
		if err := multiplyHeaderValue(&h.pixelAspect, value); err != nil {
			return fmt.Errorf("radiance: PIXASPECT: %w", err)
		}
	case "COLORCORR":
		fields := strings.Fields(value)
		if len(fields) != len(h.correction) {
			return errors.New("radiance: COLORCORR needs three values")
		}
		for i, field := range fields {
			if err := multiplyHeaderValue(&h.correction[i], field); err != nil {
				return fmt.Errorf("radiance: COLORCORR: %w", err)
			}
		}
	case "PRIMARIES":
		fields := strings.Fields(value)
		if len(fields) != len(h.primaries) {
			return errors.New("radiance: PRIMARIES needs eight values")
		}
		for i, field := range fields {
			v, err := strconv.ParseFloat(field, 64)
			if err != nil || !finite(v) {
				return errors.New("radiance: invalid PRIMARIES value")
			}
			h.primaries[i] = v
		}
		// Some ImageMagick versions write zeros for unspecified primaries.
		if h.primaries == (chromaticities{}) {
			h.primaries, h.rgbToXYZ, h.hasPrimaries = radiancePrimaries, radianceToXYZ, false
			return nil
		}
		m, err := h.primaries.rgbToXYZ()
		if err != nil {
			return err
		}
		h.rgbToXYZ, h.hasPrimaries = m, true
	}
	return nil
}

func multiplyHeaderValue(total *float64, value string) error {
	v, err := strconv.ParseFloat(value, 64)
	product := *total * v
	if err != nil || product <= 0 || !finite(product) {
		return errors.New("expected a positive finite factor")
	}
	*total = product
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
