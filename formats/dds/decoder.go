// Package dds decodes DirectDraw Surface textures.
package dds

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	legacyPixelOffset = 128
	ddpfFourCC        = 0x4
	ddpfRGB           = 0x40
	ddpfLuminance     = 0x20000
	ddpfAlpha         = 0x2
	ddpfAlphaPixels   = 0x1
	ddsdPitch         = 0x8
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "dds" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "dds",
		Description: "DirectDraw Surface textures with BC1–BC7, DXGI color formats, luminance, alpha and mipmaps",
		Extensions:  []string{".dds"},
		MimeTypes:   []string{"image/vnd.ms-dds"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && string(data[:4]) == "DDS "
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeMipLevel(data, 0)
}

// DecodeMipLevel decodes a single mipmap from DDS data. Level zero is the
// largest image. Additional levels are independent images.
func (Decoder) DecodeMipLevel(data []byte, level int) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if err := h.checkMipLevel(level); err != nil {
		return nil, err
	}
	levels := h.mipLevels(len(data))
	if len(levels) <= level {
		return nil, truncatedMip(level)
	}

	mip := levels[level]
	img, err := h.decodeSurface(&surfaceData{data: data[mip.offset : mip.offset+mip.size]}, mip)
	if err != nil {
		return nil, err
	}
	return h.result(img, levels, level), nil
}

func (h textureHeader) result(img image.Image, levels []mipSurface, level int) *picsetgo.Image {
	mip := levels[level]
	var warnings []string
	if h.mipCount > 1 && level == 0 {
		warning := fmt.Sprintf("DDS declares %d mipmap levels; using the base mipmap", h.mipCount)
		if uint64(len(levels)) != uint64(h.mipCount) {
			warning += fmt.Sprintf(" (%d levels available)", len(levels))
		}
		warnings = append(warnings, warning)
	} else if !h.legacyMultiSurface && uint64(len(levels)) < uint64(h.mipCount) {
		warnings = append(warnings, fmt.Sprintf("DDS declares %d mipmap levels, but only %d are available; using mipmap level %d", h.mipCount, len(levels), level))
	}
	switch img.(type) {
	case *FloatImage:
		warnings = append(warnings, "DDS BC6H image.Image output is an SDR preview. Native HDR samples are available in *dds.FloatImage.")
	case *DXGIFloatImage:
		warnings = append(warnings, "DDS floating-point image.Image output is an SDR preview. Native samples are available in *dds.DXGIFloatImage.")
	}

	info := make([]MipLevelInfo, len(levels))
	for i, surface := range levels {
		info[i] = surface.MipLevelInfo
	}
	meta := map[string]any{
		"width": mip.Width, "height": mip.Height, "mipmapCount": h.mipCount,
		"mipmapLevel": level, "mipmapLevels": info,
	}
	hardware := DDSMetadata{
		Compression: h.compression,
		MipmapCount: int(min(uint64(h.mipCount), uint64(math.MaxInt))),
	}
	if h.blockSize == 0 {
		format := h.legacyChannel
		if h.dx10.pixels.bytes != 0 {
			format = h.dx10.pixels.name
		}
		if format == "" {
			hardware.Compression = fmt.Sprintf("Uncompressed %d-bit RGB", h.bitsPerPixel)
		} else {
			meta["pixelFormat"] = format
			hardware.Compression = "Uncompressed " + format
		}
		meta["bitCount"] = uint32(h.bitsPerPixel)
	} else {
		meta["compression"] = h.compression
		if h.legacyFourCC != "" {
			meta["fourCC"] = h.legacyFourCC
		}
	}
	if h.offset == dx10PixelOffset {
		normalizeAlpha(img, h.dx10.miscFlags2&7, h.dx10.sRGB)
		h.dx10.addMetadata(meta, &hardware)
	} else if h.compression == "DXT2" || h.compression == "DXT4" {
		normalizeAlpha(img, 2, false)
		meta["alphaMode"] = uint32(2)
		hardware.AlphaMode = "Premultiplied"
	}
	return &picsetgo.Image{Image: img, Format: "dds", Meta: meta, Warnings: warnings, Hardware: hardware}
}

type textureHeader struct {
	width, height, offset int
	mipCount              uint32
	compression           string
	legacyFourCC          string
	blockSize             int
	bitsPerPixel, pitch   int
	masks                 [4]uint32
	legacyChannel         string
	dx10                  dx10Header
	legacyMultiSurface    bool
}

func parseHeader(data []byte) (textureHeader, error) {
	var h textureHeader
	if !(Decoder{}).Match(data) {
		return h, errors.New("not a DDS image")
	}
	if len(data) < legacyPixelOffset {
		return h, errors.New("truncated DDS header")
	}
	if binary.LittleEndian.Uint32(data[4:8]) != 124 {
		return h, errors.New("invalid DDS header size")
	}
	h.height = int(binary.LittleEndian.Uint32(data[12:16]))
	h.width = int(binary.LittleEndian.Uint32(data[16:20]))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	h.mipCount = max(1, binary.LittleEndian.Uint32(data[28:32]))
	if binary.LittleEndian.Uint32(data[76:80]) != 32 {
		return h, errors.New("unsupported DDS pixel format size")
	}

	h.offset = legacyPixelOffset
	caps2 := binary.LittleEndian.Uint32(data[112:116])
	h.legacyMultiSurface = caps2&(0xfe00|0x200000) != 0 ||
		binary.LittleEndian.Uint32(data[8:12])&0x800000 != 0 || binary.LittleEndian.Uint32(data[24:28]) > 1
	flags := binary.LittleEndian.Uint32(data[80:84])
	if flags&ddpfFourCC != 0 {
		h.compression = string(data[84:88])
		// Compressonator can store the swizzle in dwPrivateFormatBitCount
		// alongside the hardware-compatible primary FourCC.
		secondary := string(data[88:92])
		if _, ok := legacyDXT5Channels[secondary]; h.compression == "DXT5" && ok {
			h.compression = secondary
		} else if h.compression == "ATI2" && secondary == "A2XY" {
			h.compression = secondary
		}
		switch h.compression {
		case "DX10":
			var err error
			h.dx10, err = parseDX10(data, h.width, h.height)
			if err != nil {
				return h, err
			}
			h.offset, h.compression = dx10PixelOffset, h.dx10.compression
			h.legacyMultiSurface = false
			if f := h.dx10.pixels; f.bytes != 0 {
				h.bitsPerPixel = f.bytes * 8
				err = h.readPitch(data)
				return h, err
			}
		case "ATI1", "BC4U":
			h.compression = "BC4_UNORM"
		case "BC4S":
			h.compression = "BC4_SNORM"
		case "ATI2", "BC5U":
			h.compression = "BC5_UNORM"
		case "BC5S":
			h.compression = "BC5_SNORM"
		case "A2XY":
			h.legacyFourCC, h.compression = h.compression, "BC5_UNORM"
		case "BC6H":
			h.legacyFourCC, h.compression = h.compression, "BC6H_UF16"
		case "BC7L", "BC7\x00":
			h.legacyFourCC, h.compression = h.compression, "BC7"
		default:
			if _, ok := legacyDXT5Channels[h.compression]; ok {
				h.legacyFourCC, h.compression = h.compression, "DXT5"
			}
		}
		var err error
		h.blockSize, err = blockSize(h.compression)
		return h, err
	}
	h.bitsPerPixel = int(binary.LittleEndian.Uint32(data[88:92]))
	for i := range h.masks {
		h.masks[i] = binary.LittleEndian.Uint32(data[92+i*4:])
	}
	switch flags & (ddpfRGB | ddpfLuminance | ddpfAlpha) {
	case ddpfRGB:
		if h.bitsPerPixel != 24 && h.bitsPerPixel != 32 {
			return h, fmt.Errorf("unsupported DDS bit count %d", h.bitsPerPixel)
		}
		if h.masks[0] == 0 || h.masks[1] == 0 || h.masks[2] == 0 {
			return h, errors.New("unsupported DDS pixel format (missing RGB channel mask)")
		}
	case ddpfLuminance, ddpfAlpha:
		h.legacyChannel = h.channelFormat(flags)
		if h.legacyChannel == "" {
			return h, errors.New("unsupported DDS luminance or alpha channel layout")
		}
	default:
		return h, errors.New("unsupported DDS pixel format flags")
	}
	err := h.readPitch(data)
	return h, err
}

func (h *textureHeader) readPitch(data []byte) error {
	rowBytes, err := imagelimit.Bytes(h.width, h.bitsPerPixel/8)
	if err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(data[8:12])&ddsdPitch != 0 {
		pitch := uint64(binary.LittleEndian.Uint32(data[20:24]))
		if pitch < uint64(rowBytes) || pitch > imagelimit.MaxBytes {
			return fmt.Errorf("invalid DDS pitch %d, need at least %d and at most %d", pitch, rowBytes, imagelimit.MaxBytes)
		}
		h.pitch = int(pitch)
	}
	if _, err := imagelimit.Bytes(h.height, max(rowBytes, h.pitch)); err != nil {
		return err
	}
	return nil
}

func extractComponent(v, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	count := bits.OnesCount32(mask)
	shift := bits.TrailingZeros32(mask)
	maximum := (uint64(1) << count) - 1
	raw := uint64(v>>shift) & maximum
	return uint8(raw * 255 / maximum)
}

func decodeRGB(src *surfaceData, mip mipSurface, bytesPerPixel int, masks [4]uint32) (*image.NRGBA, error) {
	var img *image.NRGBA
	err := readTexelRows(src, mip, bytesPerPixel, func(start int, input []byte) {
		if img == nil {
			img = image.NewNRGBA(image.Rect(0, 0, mip.Width, mip.Height))
		}
		out := img.Pix[start*4:]
		for len(input) > 0 {
			pixel := uint32(input[0]) | uint32(input[1])<<8 | uint32(input[2])<<16
			if bytesPerPixel == 4 {
				pixel |= uint32(input[3]) << 24
			}
			out[0] = extractComponent(pixel, masks[0])
			out[1] = extractComponent(pixel, masks[1])
			out[2] = extractComponent(pixel, masks[2])
			out[3] = 255
			if masks[3] != 0 {
				out[3] = extractComponent(pixel, masks[3])
			}
			input = input[bytesPerPixel:]
			out = out[4:]
		}
	})
	return img, err
}
