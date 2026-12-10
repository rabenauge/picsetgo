package dds

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

const dx10PixelOffset = ddsfile.DX10End

type dxgiPixelFormat struct {
	name   string
	bytes  int
	model  color.Model
	decode func(*surfaceData, mipSurface, uint32, uint32) (image.Image, error)
}

type dx10Header struct {
	pixels                                                         dxgiPixelFormat
	dxgiFormat, resourceDimension, miscFlag, arraySize, miscFlags2 uint32
	compression                                                    string
	sRGB                                                           bool
}

// parseDX10 is shared with configuration inspection, so unsupported resource
// layouts and alpha semantics are rejected before any raster allocation.
func parseDX10(raw ddsfile.Header, width, height int) (dx10Header, error) {
	dx := raw.DX10
	h := dx10Header{
		dxgiFormat: dx.Format, resourceDimension: dx.Dimension, miscFlag: dx.MiscFlag,
		arraySize: dx.ArraySize, miscFlags2: dx.MiscFlags2,
	}
	switch h.dxgiFormat {
	case 71, 72: // DXGI_FORMAT_BC1_UNORM, DXGI_FORMAT_BC1_UNORM_SRGB
		h.compression = "DXT1"
	case 74, 75: // DXGI_FORMAT_BC2_UNORM, DXGI_FORMAT_BC2_UNORM_SRGB
		h.compression = "DXT3"
	case 77, 78: // DXGI_FORMAT_BC3_UNORM, DXGI_FORMAT_BC3_UNORM_SRGB
		h.compression = "DXT5"
	case 80:
		h.compression = "BC4_UNORM"
	case 81:
		h.compression = "BC4_SNORM"
	case 83:
		h.compression = "BC5_UNORM"
	case 84:
		h.compression = "BC5_SNORM"
	case 95:
		h.compression = "BC6H_UF16"
	case 96:
		h.compression = "BC6H_SF16"
	case 98, 99:
		h.compression = "BC7"
	default:
		var ok bool
		if h.pixels, ok = integerDXGI(h.dxgiFormat); ok {
			if h.pixels.model == color.NRGBA64Model {
				if _, err := imagelimit.Bytes(width, height, 8); err != nil {
					return h, err
				}
			}
		} else if h.pixels, ok = floatDXGI(h.dxgiFormat); !ok {
			return h, fmt.Errorf("unsupported DDS DX10 DXGI format %d", h.dxgiFormat)
		}
	}
	h.sRGB = ddsfile.DXGISRGB(h.dxgiFormat)
	if h.resourceDimension != ddsfile.Dimension2D {
		return h, fmt.Errorf("unsupported DDS DX10 resource dimension %d (only 2D textures are supported)", h.resourceDimension)
	}
	legacyCaps2 := raw.Caps2
	if h.miscFlag&ddsfile.DX10Cube != 0 || legacyCaps2&(ddsfile.CubeFlag|ddsfile.CubeFaces) != 0 {
		return h, errors.New("unsupported DDS DX10 cubemap")
	}
	if legacyCaps2&ddsfile.VolumeFlag != 0 {
		return h, errors.New("unsupported DDS DX10 volume texture")
	}
	if raw.Depth > 1 || raw.Flags&ddsfile.DepthFlag != 0 {
		return h, errors.New("invalid DDS DX10 depth for a 2D texture")
	}
	if h.miscFlag != 0 {
		return h, fmt.Errorf("unsupported DDS DX10 miscellaneous flags %#x", h.miscFlag)
	}
	if h.arraySize != 1 {
		return h, fmt.Errorf("unsupported DDS DX10 array size %d (must be 1)", h.arraySize)
	}
	if h.miscFlags2&^uint32(7) != 0 || h.miscFlags2&7 > 3 {
		return h, fmt.Errorf("unsupported DDS DX10 alpha flags %#x", h.miscFlags2)
	}
	return h, nil
}

// Floating-point images apply their alpha mode when native or preview samples
// are requested. For integer rasters, normalize the stored pixels once.
func normalizeAlpha(img image.Image, alphaMode uint32, srgb bool) {
	if alphaMode != 2 && alphaMode != 3 {
		return
	}
	switch p := img.(type) {
	case *image.NRGBA:
		for i := 0; i < len(p.Pix); i += 4 {
			rgba := p.Pix[i : i+4]
			switch {
			case alphaMode == 3:
				rgba[3] = 255
			case srgb:
				straight := texturebc.Unpremultiply8([4]byte(rgba), true)
				copy(rgba, straight[:])
			case rgba[3] != 255:
				for c := range 3 {
					rgba[c] = byte(straightChannel(uint32(rgba[c]), uint32(rgba[3]), 255))
				}
			}
		}
	case *image.NRGBA64:
		for i := 0; i < len(p.Pix); i += 8 {
			rgba := p.Pix[i : i+8]
			if alphaMode == 3 {
				binary.BigEndian.PutUint16(rgba[6:], 65535)
				continue
			}
			a := uint32(binary.BigEndian.Uint16(rgba[6:]))
			if a < 65535 {
				for c := 0; c < 6; c += 2 {
					value := uint32(binary.BigEndian.Uint16(rgba[c:]))
					binary.BigEndian.PutUint16(rgba[c:], uint16(straightChannel(value, a, 65535)))
				}
			}
		}
	}
}

// value and maximum are at most 65535, so their product fits in uint32.
func straightChannel(value, alpha, maximum uint32) uint32 {
	if alpha == 0 {
		return 0
	}
	return min(maximum, value*maximum/alpha)
}

func (h dx10Header) addMetadata(meta map[string]any, hardware *DDSMetadata) {
	alphaMode := h.miscFlags2 & 7
	meta["header"], meta["dxgiFormat"] = "DX10", h.dxgiFormat
	meta["resourceDimension"], meta["arraySize"] = h.resourceDimension, h.arraySize
	meta["miscFlag"], meta["miscFlags2"] = h.miscFlag, h.miscFlags2
	meta["alphaMode"], meta["sRGB"] = alphaMode, h.sRGB
	hardware.DxgiFormat = fmt.Sprintf("Format %d", h.dxgiFormat)
	hardware.ResourceDimension = "2D Texture"
	hardware.AlphaMode = ddsfile.AlphaMode(h.miscFlags2)
	hardware.SRGB = h.sRGB
}
