// Package tga registers decoding and encoding for Truevision TGA/TARGA images.
// For TGA 2.0 author, comment and software fields, see
// [github.com/rabenauge/picsetgo/metadata/tga].
package tga

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const headerSize = 18

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "tga" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "tga",
		Description: "Truevision TGA/TARGA image",
		Extensions:  []string{".tga", ".vda", ".icb", ".vst"},
		MimeTypes:   []string{"image/x-tga"},
	}
}

func (Decoder) Match(data []byte) bool {
	if len(data) < headerSize {
		return false
	}
	imageType := data[2]
	if !supportedImageType(imageType) {
		return false
	}
	w := binary.LittleEndian.Uint16(data[12:14])
	h := binary.LittleEndian.Uint16(data[14:16])
	depth := data[16]
	return w > 0 && h > 0 && supportedDepth(imageType, depth)
}

type header struct {
	IDLength        uint8
	ColorMapType    uint8
	ImageType       uint8
	ColorMapFirst   uint16
	ColorMapLength  uint16
	ColorMapDepth   uint8
	XOrigin         uint16
	YOrigin         uint16
	Width           uint16
	Height          uint16
	PixelDepth      uint8
	ImageDescriptor uint8
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a TGA image")
	}
	h := parseHeader(data[:headerSize])
	pos := headerSize + int(h.IDLength)
	if pos > len(data) {
		return nil, errors.New("TGA image ID overruns input")
	}

	palette := color.Palette(nil)
	if h.ColorMapType != 0 {
		pal, next, err := readColorMap(h, data, pos)
		if err != nil {
			return nil, err
		}
		palette = pal
		pos = next
	}

	width := int(h.Width)
	height := int(h.Height)
	pixelBytes := pixelBytesFor(h)
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return nil, err
	}
	expected, err := imagelimit.Bytes(pixels, pixelBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid TGA pixel data size: %w", err)
	}
	if pos > len(data) {
		return nil, errors.New("TGA image data offset overruns input")
	}

	raster := data[pos:]
	if isRLE(h.ImageType) {
		raster, err = unpackRLE(raster, pixelBytes, pixels)
		if err != nil {
			return nil, err
		}
	} else if len(raster) < expected {
		return nil, fmt.Errorf("TGA image data too short: got %d bytes, need %d", len(raster), expected)
	}
	raster = raster[:expected]

	img, mode, err := render(h, palette, raster)
	if err != nil {
		return nil, err
	}

	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":        width,
			"height":       height,
			"imageType":    int(h.ImageType),
			"bitsPerPixel": int(h.PixelDepth),
			"colorMapped":  h.ColorMapType != 0,
			"compressed":   isRLE(h.ImageType),
			"origin":       originName(h.ImageDescriptor),
			"alphaBits":    int(h.ImageDescriptor & 0x0f),
			"mode":         mode,
		},
	}, nil
}

func parseHeader(data []byte) header {
	return header{
		IDLength:        data[0],
		ColorMapType:    data[1],
		ImageType:       data[2],
		ColorMapFirst:   binary.LittleEndian.Uint16(data[3:5]),
		ColorMapLength:  binary.LittleEndian.Uint16(data[5:7]),
		ColorMapDepth:   data[7],
		XOrigin:         binary.LittleEndian.Uint16(data[8:10]),
		YOrigin:         binary.LittleEndian.Uint16(data[10:12]),
		Width:           binary.LittleEndian.Uint16(data[12:14]),
		Height:          binary.LittleEndian.Uint16(data[14:16]),
		PixelDepth:      data[16],
		ImageDescriptor: data[17],
	}
}

func supportedImageType(t uint8) bool {
	switch t {
	case 1, 2, 3, 9, 10, 11:
		return true
	default:
		return false
	}
}

func supportedDepth(imageType, depth uint8) bool {
	switch imageType {
	case 1, 9:
		return depth == 8
	case 2, 10:
		return depth == 15 || depth == 16 || depth == 24 || depth == 32
	case 3, 11:
		return depth == 8 || depth == 16
	default:
		return false
	}
}

func isRLE(imageType uint8) bool { return imageType == 9 || imageType == 10 || imageType == 11 }

func pixelBytesFor(h header) int {
	return (int(h.PixelDepth) + 7) / 8
}

func readColorMap(h header, data []byte, pos int) (color.Palette, int, error) {
	if h.ColorMapType != 1 {
		return nil, pos, fmt.Errorf("unsupported TGA color map type %d", h.ColorMapType)
	}
	entryBytes := (int(h.ColorMapDepth) + 7) / 8
	switch h.ColorMapDepth {
	case 15, 16, 24, 32:
	default:
		return nil, pos, fmt.Errorf("unsupported TGA color map depth %d", h.ColorMapDepth)
	}
	size := int(h.ColorMapLength) * entryBytes
	if pos+size > len(data) {
		return nil, pos, errors.New("TGA color map overruns input")
	}
	palLen := int(h.ColorMapFirst) + int(h.ColorMapLength)
	if palLen > 256 {
		return nil, pos, fmt.Errorf("unsupported TGA color map index range %d", palLen)
	}
	pal := make(color.Palette, palLen)
	for i := range pal {
		pal[i] = color.RGBA{A: 255}
	}
	for i := 0; i < int(h.ColorMapLength); i++ {
		o := pos + i*entryBytes
		pal[int(h.ColorMapFirst)+i] = decodeColor(data[o:o+entryBytes], h.ColorMapDepth, h.ImageDescriptor)
	}
	return pal, pos + size, nil
}

func unpackRLE(src []byte, pixelBytes, pixels int) ([]byte, error) {
	expected, err := imagelimit.Bytes(pixelBytes, pixels)
	if err != nil {
		return nil, fmt.Errorf("invalid TGA RLE output size: %w", err)
	}
	out := make([]byte, 0, expected)
	for i := 0; i < len(src) && len(out) < expected; {
		packet := src[i]
		i++
		count := int(packet&0x7f) + 1
		if count > (expected-len(out))/pixelBytes {
			return nil, errors.New("TGA RLE packet exceeds image size")
		}
		if packet&0x80 != 0 {
			if i+pixelBytes > len(src) {
				return nil, errors.New("TGA RLE packet missing pixel")
			}
			pixel := src[i : i+pixelBytes]
			i += pixelBytes
			start := len(out)
			out = out[:start+count*pixelBytes]
			run := out[start:]
			for n := copy(run, pixel); n < len(run); {
				n += copy(run[n:], run[:n])
			}
		} else {
			bytes := count * pixelBytes
			if i+bytes > len(src) {
				return nil, errors.New("TGA RLE raw packet overruns input")
			}
			out = append(out, src[i:i+bytes]...)
			i += bytes
		}
	}
	if len(out) < expected {
		return nil, fmt.Errorf("TGA RLE output too short: got %d bytes, need %d", len(out), expected)
	}
	return out[:expected], nil
}

func render(h header, palette color.Palette, raster []byte) (image.Image, string, error) {
	width := int(h.Width)
	height := int(h.Height)
	pixelBytes := pixelBytesFor(h)
	rect := image.Rect(0, 0, width, height)
	switch h.ImageType {
	case 1, 9:
		if len(palette) == 0 {
			return nil, "", errors.New("TGA color-mapped image has no palette")
		}
		img := image.NewPaletted(rect, palette)
		for y := range height {
			src := raster[:width]
			raster = raster[width:]
			if len(palette) < 256 {
				for _, idx := range src {
					if int(idx) >= len(palette) {
						return nil, "", fmt.Errorf("TGA color index %d outside palette size %d", idx, len(palette))
					}
				}
			}
			start := h.outputRow(y) * img.Stride
			dst := img.Pix[start : start+width]
			copy(dst, src)
			if h.ImageDescriptor&0x10 != 0 {
				slices.Reverse(dst)
			}
		}
		return img, "indexed-8", nil
	case 2, 10, 3, 11:
		gray := h.ImageType == 3 || h.ImageType == 11
		img := image.NewNRGBA(rect)
		srcStride := width * pixelBytes
		for y := range height {
			start := h.outputRow(y) * img.Stride
			dst := img.Pix[start : start+img.Stride]
			src := raster[:srcStride]
			raster = raster[srcStride:]
			renderColorRow(dst, src, h, gray)
		}
		if gray {
			return img, grayscaleMode(h.PixelDepth), nil
		}
		return img, truecolorMode(h.PixelDepth), nil
	default:
		return nil, "", fmt.Errorf("unsupported TGA image type %d", h.ImageType)
	}
}

func (h header) outputRow(y int) int {
	if h.ImageDescriptor&0x20 == 0 {
		return int(h.Height) - 1 - y
	}
	return y
}

func renderColorRow(dst, src []byte, h header, gray bool) {
	offset, step := 0, 4
	if h.ImageDescriptor&0x10 != 0 {
		offset, step = len(dst)-4, -4
	}
	switch {
	case gray:
		size := pixelBytesFor(h)
		for len(src) > 0 {
			putNRGBA(dst[offset:], decodeGray(src, h.PixelDepth))
			offset += step
			src = src[size:]
		}
	case h.PixelDepth == 24 && step == 4:
		for i, j := 0, 0; i+2 < len(src); i, j = i+3, j+4 {
			_ = dst[j+3]
			dst[j], dst[j+1], dst[j+2], dst[j+3] = src[i+2], src[i+1], src[i], 255
		}
	case h.PixelDepth == 32 && step == 4:
		for i := 0; i+3 < len(src); i += 4 {
			_ = dst[i+3]
			dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
		}
	case h.PixelDepth == 24:
		for len(src) > 0 {
			putNRGBA(dst[offset:], decodeBGR(src, 255))
			offset += step
			src = src[3:]
		}
	case h.PixelDepth == 32:
		for len(src) > 0 {
			putNRGBA(dst[offset:], decodeBGR(src, src[3]))
			offset += step
			src = src[4:]
		}
	default:
		for len(src) > 0 {
			putNRGBA(dst[offset:], decodeColor16(src, h.ImageDescriptor))
			offset += step
			src = src[2:]
		}
	}
}

func putNRGBA(dst []byte, c color.NRGBA) {
	pixel := dst[:4]
	pixel[0], pixel[1], pixel[2], pixel[3] = c.R, c.G, c.B, c.A
}

func decodeColor(pixel []byte, depth uint8, descriptor uint8) color.NRGBA {
	switch depth {
	case 15, 16:
		return decodeColor16(pixel, descriptor)
	case 24:
		return decodeBGR(pixel, 255)
	case 32:
		return decodeBGR(pixel, pixel[3])
	default:
		return color.NRGBA{A: 255}
	}
}

func decodeBGR(pixel []byte, alpha byte) color.NRGBA {
	return color.NRGBA{R: pixel[2], G: pixel[1], B: pixel[0], A: alpha}
}

func decodeColor16(pixel []byte, descriptor uint8) color.NRGBA {
	v := binary.LittleEndian.Uint16(pixel[:2])
	a := uint8(255)
	if descriptor&0x0f != 0 && v&0x8000 == 0 {
		a = 0
	}
	return color.NRGBA{
		R: scale5[(v>>10)&0x1f],
		G: scale5[(v>>5)&0x1f],
		B: scale5[v&0x1f],
		A: a,
	}
}

func decodeGray(pixel []byte, depth uint8) color.NRGBA {
	if depth == 16 {
		return color.NRGBA{R: pixel[0], G: pixel[0], B: pixel[0], A: pixel[1]}
	}
	return color.NRGBA{R: pixel[0], G: pixel[0], B: pixel[0], A: 255}
}

var scale5 = func() [32]uint8 {
	var values [32]uint8
	for i := range values {
		values[i] = uint8(i * 255 / 31)
	}
	return values
}()

func originName(descriptor uint8) string {
	horizontal := "left"
	if descriptor&0x10 != 0 {
		horizontal = "right"
	}
	vertical := "bottom"
	if descriptor&0x20 != 0 {
		vertical = "top"
	}
	return vertical + "-" + horizontal
}

func truecolorMode(depth uint8) string {
	return fmt.Sprintf("truecolor-%d", depth)
}

func grayscaleMode(depth uint8) string {
	return fmt.Sprintf("grayscale-%d", depth)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !(Decoder{}).Match(data) {
		return image.Config{}, image.ErrFormat
	}
	h := parseHeader(data)
	return image.Config{Width: int(h.Width), Height: int(h.Height)}, nil
}
