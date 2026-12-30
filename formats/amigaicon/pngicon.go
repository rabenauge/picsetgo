package amigaicon

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/pngimage"
	"github.com/rabenauge/picsetgo/internal/workbench"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

func isPNG(data []byte) bool {
	return len(data) >= len(pngSignature) && string(data[:len(pngSignature)]) == pngSignature
}

func matchesPNGIcon(data []byte) bool { return workbench.MatchPNG(data) }

func decodePNGIcon(data []byte) (*picsetgo.Image, error) {
	return decodePNGIconLimited(data, picsetgo.DecodeLimits{})
}

func decodePNGIconLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	end, _ := workbench.ScanPNG(data, false, nil)
	if end == 0 {
		return nil, errors.New("missing or truncated normal PNG icon stream")
	}
	// Both states can remain live through IconMetadata.Selected. Check
	// their headers before starting either pixel decoder.
	var total int64
	for _, state := range [][]byte{data[:end], data[end:]} {
		if !isPNG(state) {
			continue
		}
		cfg, err := pngimage.DecodeConfig(bytes.NewReader(state))
		if err != nil {
			continue
		} // Preserve the damaged-state fallback below.
		n, err := limits.RasterBytes(cfg)
		if err != nil {
			return nil, err
		}
		total += int64(n)
	}
	if err := limits.CheckBytes(total); err != nil {
		return nil, err
	}
	normal, normalErr := pngimage.Decode(data[:end])
	var selected image.Image
	var selectedErr error
	imageCount := 1
	if isPNG(data[end:]) {
		imageCount++
		selected, selectedErr = pngimage.Decode(data[end:])
	}
	if normalErr != nil && selected == nil {
		return nil, fmt.Errorf("cannot decode PNG icon: %w", errors.Join(normalErr, selectedErr))
	}

	icon := &picsetgo.Image{Format: "amigaicon", Image: normal}
	if normalErr != nil {
		icon.Image = selected
		icon.Warnings = append(icon.Warnings, fmt.Sprintf("PNG icon normal image ignored: %v", normalErr))
	} else if selectedErr != nil {
		icon.Warnings = append(icon.Warnings, fmt.Sprintf("PNG icon selected image ignored: %v", selectedErr))
	} else if selected != nil {
		icon.Hardware = IconMetadata{Selected: selected}
	}
	bounds := icon.Bounds()
	icon.Meta = map[string]any{
		"variant":       "pngicon",
		"width":         bounds.Dx(),
		"height":        bounds.Dy(),
		"imageCount":    imageCount,
		"selectedImage": normalErr != nil,
	}
	return icon, nil
}

// ImageConfig inspects PNG icons. Classic DiskObject extensions may
// override the gadget dimensions, so their size is known only at decode.
func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !isPNG(data) {
		return image.Config{}, nil
	}
	return png.DecodeConfig(bytes.NewReader(data))
}
