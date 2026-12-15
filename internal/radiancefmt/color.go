package radiancefmt

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Multiply accumulates repeated EXPOSURE or PIXASPECT declarations.
func Multiply(total *float64, value string) error {
	v, err := strconv.ParseFloat(value, 64)
	product := *total * v
	if err != nil || product <= 0 || math.IsNaN(product) || math.IsInf(product, 0) {
		return errors.New("expected a positive finite factor")
	}
	*total = product
	return nil
}

// Correct applies one complete COLORCORR record atomically.
func Correct(total *[3]float64, value string) error {
	fields := strings.Fields(value)
	if len(fields) != 3 {
		return errors.New("radiance: COLORCORR needs three values")
	}
	next := *total
	for i, s := range fields {
		if err := Multiply(&next[i], s); err != nil {
			return fmt.Errorf("radiance: COLORCORR: %w", err)
		}
	}
	*total = next
	return nil
}

// Primaries returns the RGB and white point xy pairs in header order.
func Primaries(value string) (xy [8]float64, err error) {
	fields := strings.Fields(value)
	if len(fields) != len(xy) {
		return xy, errors.New("radiance: PRIMARIES needs eight values")
	}
	for i, s := range fields {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return xy, errors.New("radiance: invalid PRIMARIES value")
		}
		xy[i] = v
	}
	return xy, nil
}
