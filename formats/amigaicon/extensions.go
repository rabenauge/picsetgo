package amigaicon

import (
	"bytes"
	"errors"
	"fmt"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/workbench"
)

type iconTail struct {
	toolTypes     [][]byte
	imageEnd, end int
}

func readIconTail(data []byte) (iconTail, error) {
	tail, err := workbench.ReadTail(data)
	return iconTail{toolTypes: tail.ToolTypes, imageEnd: tail.ImageEnd, end: tail.End}, err
}

// colorExtensions returns recognized=true even when a color extension failed,
// so classic fallback can be restricted to the actual image section.
func colorExtensions(data []byte, tail iconTail, limits picsetgo.DecodeLimits) (out *picsetgo.Image, recognized bool, warnings []string, limitErr error) {
	if len(data)-tail.end >= 4 && string(data[tail.end:tail.end+4]) == "FORM" {
		recognized = true
		img, err := decodeGlowIconLimited(data[tail.end:], limits)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, true, nil, err
		}
		if err == nil {
			img.Meta["type"] = data[48]
			img.Meta["imageOffset"] = tail.end
			return img, true, nil, nil
		}
		warnings = append(warnings, fmt.Sprintf("GlowIcon ignored: %v", err))
	}
	var lines [2][][]byte
	for _, line := range tail.toolTypes {
		if bytes.HasPrefix(line, []byte("IM1=")) {
			lines[0] = append(lines[0], line[4:])
		}
		if bytes.HasPrefix(line, []byte("IM2=")) {
			lines[1] = append(lines[1], line[4:])
		}
	}
	count := 0
	for _, state := range lines {
		if len(state) > 0 {
			count++
		}
	}
	if count == 0 {
		return nil, recognized, warnings, nil
	}
	recognized = true
	for state, payloads := range lines {
		if len(payloads) == 0 {
			continue
		}
		img, err := decodeNewIconLimited(payloads, limits)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, true, nil, err
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("NewIcon image %d ignored: %v", state+1, err))
			continue
		}
		if out != nil {
			continue
		}
		if state == 1 {
			warnings = append(warnings, "NewIcon normal image unavailable; using selected image")
		}
		colors := (int(payloads[0][3])-0x21)<<6 | (int(payloads[0][4]) - 0x21)
		out = &picsetgo.Image{Image: img, Format: "amigaicon", Meta: map[string]any{
			"variant": "newicon", "width": img.Bounds().Dx(), "height": img.Bounds().Dy(), "type": data[48],
			"colors": colors, "depth": max(1, bits.Len(uint(colors-1))), "imageCount": count, "selectedImage": state == 1,
		}}
	}
	if out != nil {
		out.Warnings = warnings
	}
	return out, recognized, warnings, nil
}
