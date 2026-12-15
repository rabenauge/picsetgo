// Package exifgps decodes EXIF position measurements from TIFF and RAW files.
package exifgps

import (
	"encoding/binary"
	"math"
	"strings"
)

// Measurement reads latitude (tag 2), longitude (4) or altitude (6)
// with the reference value from the preceding tag.
func Measurement(tag uint16, order binary.ByteOrder, raw, ref []byte) (float64, bool) {
	coord := tag == 2 || tag == 4
	if coord && len(raw) != 24 || !coord && (tag != 6 || len(raw) != 8) {
		return 0, false
	}
	var value float64
	for i := 0; i < len(raw); i += 8 {
		n, q := order.Uint32(raw[i:]), order.Uint32(raw[i+4:])
		if q == 0 {
			return 0, false
		}
		part := float64(n) / float64(q)
		if i > 0 && part >= 60 {
			return 0, false
		}
		value += part / []float64{1, 60, 3600}[i/8]
	}
	if !coord {
		if len(ref) > 0 && ref[0] == 1 {
			value = -value
		}
		return value, true
	}
	dirs, maxDegrees := "NS", 90.0
	if tag == 4 {
		dirs, maxDegrees = "EW", 180
	}
	if len(ref) != 2 || ref[1] != 0 || strings.IndexByte(dirs, ref[0]) < 0 || value > maxDegrees {
		return 0, false
	}
	if ref[0] == dirs[1] {
		value = -value
	}
	return math.Round(value*1e10) / 1e10, true
}
