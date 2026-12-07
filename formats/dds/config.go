package dds

import (
	"image"
	"image/color"
	"io"
)

// DecodeConfig reads the DDS header without decompressing or reading pixels.
// It reports the geometry of the largest mipmap.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readTextureHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	switch {
	case h.dx10.pixels.model != nil:
		model = h.dx10.pixels.model
	case h.legacyChannel == "L8":
		model = color.GrayModel
	case h.legacyChannel == "L16":
		model = color.Gray16Model
	case h.compression == "BC6H_UF16" || h.compression == "BC6H_SF16":
		model = color.NRGBA64Model
	}
	return image.Config{ColorModel: model, Width: h.width, Height: h.height}, nil
}
