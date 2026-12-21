package amigaicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/png"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/pngimage"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

func isPNG(data []byte) bool {
	return len(data) >= len(pngSignature) && string(data[:len(pngSignature)]) == pngSignature
}

func matchesPNGIcon(data []byte) bool {
	end, hasMetadata := scanPNGIconStream(data, false)
	if end == 0 {
		return false
	}
	if hasMetadata {
		return true
	}
	selected := data[end:]
	selectedEnd, _ := scanPNGIconStream(selected, true)
	if selectedEnd == 0 {
		return false
	}
	_, err := png.DecodeConfig(bytes.NewReader(selected[:selectedEnd]))
	return err == nil
}

// scanPNGIconStream follows chunk boundaries through IEND, so an embedded
// PNG signature or chunk name inside image data cannot match. The first
// stream can still yield a reliable boundary if its pixel data is damaged.
func scanPNGIconStream(data []byte, verifyChecksums bool) (end int, hasMetadata bool) {
	if !isPNG(data) {
		return 0, false
	}
	const chunkOverhead = 12 // length, type and CRC
	seenIDAT := false
	for offset := len(pngSignature); len(data)-offset >= chunkOverhead; {
		length := binary.BigEndian.Uint32(data[offset:])
		if length > 0x7fffffff || uint64(length) > uint64(len(data)-offset-chunkOverhead) {
			break
		}
		next := offset + chunkOverhead + int(length)
		kind := string(data[offset+4 : offset+8])
		if offset == len(pngSignature) {
			if kind != "IHDR" || length != 13 {
				return 0, false
			}
		} else if kind == "IHDR" {
			return 0, false
		}
		if kind == "icOn" || verifyChecksums {
			validCRC := crc32.ChecksumIEEE(data[offset+4:next-4]) == binary.BigEndian.Uint32(data[next-4:next])
			if verifyChecksums && !validCRC {
				return 0, false
			}
			hasMetadata = hasMetadata || (kind == "icOn" && validCRC)
		}
		switch kind {
		case "IDAT":
			seenIDAT = true
		case "IEND":
			if seenIDAT && length == 0 {
				return next, hasMetadata
			}
			return 0, false
		}
		offset = next
	}
	return 0, false
}

func decodePNGIcon(data []byte) (*picsetgo.Image, error) {
	return decodePNGIconLimited(data, picsetgo.DecodeLimits{})
}

func decodePNGIconLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	end, _ := scanPNGIconStream(data, false)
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
