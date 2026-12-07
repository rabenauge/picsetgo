package xpm

import (
	_ "embed"
	"image/color"
	"strconv"
	"strings"
	"sync"
)

// x11RGB is the X.Org rgb 1.1.1 color database.
// See docs/licenses/xorg-rgb-COPYING for the upstream license.
//
//go:embed rgb.txt
var x11RGB string

var x11Colors = sync.OnceValue(func() map[string]color.NRGBA {
	colors := make(map[string]color.NRGBA)
	for line := range strings.Lines(x11RGB) {
		fields := strings.Fields(line)
		if len(fields) < 4 || strings.HasPrefix(fields[0], "!") {
			continue
		}
		r, rErr := strconv.ParseUint(fields[0], 10, 8)
		g, gErr := strconv.ParseUint(fields[1], 10, 8)
		b, bErr := strconv.ParseUint(fields[2], 10, 8)
		if rErr != nil || gErr != nil || bErr != nil {
			continue
		}
		name := strings.ToLower(strings.Join(fields[3:], ""))
		colors[name] = color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
	}
	return colors
})

func selectColorSpec(definition string) string {
	fields := strings.Fields(definition)
	var key string
	start := 0
	for i, field := range fields {
		// A key is followed by a value, which can itself look like a key.
		if key != "" && i == start {
			continue
		}
		switch field {
		case "s", "m", "g4", "g", "c":
			if key == "c" {
				return strings.Join(fields[start:i], " ")
			}
			key, start = field, i+1
		}
	}
	// Preserve the last-field fallback when no color key was found.
	if key != "" && start < len(fields) {
		return strings.Join(fields[start:], " ")
	}
	if len(fields) > 0 {
		return fields[len(fields)-1]
	}
	return ""
}

func decodeColorSpec(spec string) (color.NRGBA, bool) {
	if strings.EqualFold(spec, "None") {
		return color.NRGBA{}, true
	}
	if spec == "" {
		return color.NRGBA{}, false
	}
	hex, numeric := strings.CutPrefix(spec, "#")
	if !numeric {
		name := strings.ToLower(strings.Join(strings.Fields(spec), ""))
		col, ok := x11Colors()[name]
		return col, ok
	}
	if len(hex) != 3 && len(hex) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(hex, 16, 24)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(hex) == 3 {
		return color.NRGBA{R: uint8(v>>8) * 17, G: uint8(v>>4&0xf) * 17, B: uint8(v&0xf) * 17, A: 255}, true
	}
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, true
}
