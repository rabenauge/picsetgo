// Package tga registers a decoder for Truevision TGA/TARGA images.
package tga

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const headerSize = 18

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "tga" }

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
			for j := 0; j < count; j++ {
				out = append(out, pixel...)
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
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return nil, "", err
	}

	switch h.ImageType {
	case 1, 9:
		if len(palette) == 0 {
			return nil, "", errors.New("TGA color-mapped image has no palette")
		}
		img := image.NewPaletted(image.Rect(0, 0, width, height), palette)
		for i := 0; i < pixels; i++ {
			x, y := orientPixel(i, width, height, h.ImageDescriptor)
			idx := raster[i*pixelBytes]
			if int(idx) >= len(palette) {
				return nil, "", fmt.Errorf("TGA color index %d outside palette size %d", idx, len(palette))
			}
			img.SetColorIndex(x, y, idx)
		}
		return img, "indexed-8", nil
	case 2, 10:
		img := image.NewNRGBA(image.Rect(0, 0, width, height))
		for i := 0; i < pixels; i++ {
			x, y := orientPixel(i, width, height, h.ImageDescriptor)
			o := i * pixelBytes
			img.SetNRGBA(x, y, decodeColor(raster[o:o+pixelBytes], h.PixelDepth, h.ImageDescriptor))
		}
		return img, truecolorMode(h.PixelDepth), nil
	case 3, 11:
		img := image.NewNRGBA(image.Rect(0, 0, width, height))
		for i := 0; i < pixels; i++ {
			x, y := orientPixel(i, width, height, h.ImageDescriptor)
			o := i * pixelBytes
			c := decodeGray(raster[o:o+pixelBytes], h.PixelDepth)
			img.SetNRGBA(x, y, c)
		}
		return img, grayscaleMode(h.PixelDepth), nil
	default:
		return nil, "", fmt.Errorf("unsupported TGA image type %d", h.ImageType)
	}
}

func orientPixel(i, width, height int, descriptor uint8) (int, int) {
	x := i % width
	y := i / width
	if descriptor&0x10 != 0 {
		x = width - 1 - x
	}
	if descriptor&0x20 == 0 {
		y = height - 1 - y
	}
	return x, y
}

func decodeColor(pixel []byte, depth uint8, descriptor uint8) color.NRGBA {
	switch depth {
	case 15, 16:
		v := binary.LittleEndian.Uint16(pixel[:2])
		a := uint8(255)
		if descriptor&0x0f != 0 && v&0x8000 == 0 {
			a = 0
		}
		return color.NRGBA{
			R: scale5(uint8((v >> 10) & 0x1f)),
			G: scale5(uint8((v >> 5) & 0x1f)),
			B: scale5(uint8(v & 0x1f)),
			A: a,
		}
	case 24:
		return color.NRGBA{R: pixel[2], G: pixel[1], B: pixel[0], A: 255}
	case 32:
		return color.NRGBA{R: pixel[2], G: pixel[1], B: pixel[0], A: pixel[3]}
	default:
		return color.NRGBA{A: 255}
	}
}

func decodeGray(pixel []byte, depth uint8) color.NRGBA {
	if depth == 16 {
		return color.NRGBA{R: pixel[0], G: pixel[0], B: pixel[0], A: pixel[1]}
	}
	return color.NRGBA{R: pixel[0], G: pixel[0], B: pixel[0], A: 255}
}

func scale5(v uint8) uint8 {
	return uint8((uint16(v) * 255) / 31)
}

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
