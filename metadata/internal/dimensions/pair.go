// Package dimensions parses positive axis pairs for physical image metadata.
package dimensions

import (
	"strconv"
	"strings"
)

// Parse accepts two positive unsigned integers separated by a colon.
func Parse(s string, bits int) (uint32, uint32, bool) {
	x, y, ok := strings.Cut(s, ":")
	if !ok {
		return 0, 0, false
	}
	a, errA := strconv.ParseUint(x, 10, bits)
	b, errB := strconv.ParseUint(y, 10, bits)
	return uint32(a), uint32(b), errA == nil && errB == nil && a > 0 && b > 0
}
