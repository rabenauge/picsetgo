package tpl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"reflect"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"golang.org/x/image/draw"
)

// Encoder writes a TPL with a single texture. Nil options use RGBA8.
type Encoder struct{}

// EncodeOptions sets the GX format and number of additional mip levels for
// a single texture. For indexed formats set PaletteFormat to the desired TLUT.
type EncodeOptions struct {
	Format        PixelFormat
	PaletteFormat PaletteFormat
	Mipmaps       int
}

// Texture describes one texture to write. Levels starts with the base image,
// followed by half-sized mipmaps. A nil Sampler uses clamp and linear filtering.
type Texture struct {
	Format        PixelFormat
	PaletteFormat PaletteFormat
	Levels        []image.Image
	Sampler       *Sampler
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if img == nil {
		return errors.New("TPL export requires an image")
	}
	opts := EncodeOptions{Format: RGBA8, PaletteFormat: PaletteRGB5A3}
	switch value := options.(type) {
	case nil:
	case *EncodeOptions:
		if value != nil {
			opts = *value
		}
	default:
		return fmt.Errorf("%w: expected *tpl.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	size, err := gxSize(img.Image)
	if err != nil {
		return err
	}
	if err := validateMipCount(size, opts.Mipmaps); err != nil {
		return fmt.Errorf("%w: %s", picsetgo.ErrInvalidEncodeOptions, err)
	}
	levels := make([]image.Image, 1, opts.Mipmaps+1)
	levels[0] = img.Image
	for i := 1; i <= opts.Mipmaps; i++ {
		width, height := mipSize(size.X, size.Y, i)
		level := image.NewNRGBA(image.Rect(0, 0, width, height))
		prev := levels[i-1]
		draw.ApproxBiLinear.Scale(level, level.Bounds(), prev, prev.Bounds(), draw.Src, nil)
		levels = append(levels, level)
	}
	return EncodeTextures(w, []Texture{{Format: opts.Format, PaletteFormat: opts.PaletteFormat, Levels: levels}})
}

type encodedTexture struct {
	palette        []byte
	levels         [][]byte
	palettePadding int
	texturePadding int
}

// EncodeTextures writes a TPL archive with one or more explicit textures. It
// leaves the writer open. Each indexed texture shares a palette across its levels.
func EncodeTextures(w io.Writer, textures []Texture) error {
	if w == nil {
		return errors.New("TPL export requires a writer")
	}
	if len(textures) == 0 {
		return errors.New("TPL export requires at least one texture")
	}
	headers, err := imagelimit.Bytes(len(textures), descriptorSize+textureHeaderSize)
	if err != nil {
		return err
	}
	directorySize, err := imagelimit.Add(fileHeaderSize, headers)
	if err != nil {
		return err
	}
	for _, texture := range textures {
		if texture.Format.paletteLimit() > 0 {
			directorySize += paletteHeaderSize
		}
	}
	if directorySize > imagelimit.MaxBytes {
		return errors.New("TPL directory exceeds size limit")
	}
	directory := make([]byte, directorySize)
	copy(directory, magic)
	binary.BigEndian.PutUint32(directory[4:], uint32(len(textures)))
	binary.BigEndian.PutUint32(directory[8:], fileHeaderSize)
	entries := make([]encodedTexture, 0, len(textures))
	headerOffset := fileHeaderSize + len(textures)*descriptorSize
	offset := directorySize
	for index, texture := range textures {
		entry, end, nextHeader, err := encodeEntry(texture, index, directory, headerOffset, offset)
		if err != nil {
			return fmt.Errorf("TPL texture %d: %w", index, err)
		}
		entries = append(entries, entry)
		offset, headerOffset = end, nextHeader
	}
	if err := writeChunk(w, directory); err != nil {
		return err
	}
	var padding [tileAlignment]byte
	for _, entry := range entries {
		if entry.palette != nil {
			if err := writeChunk(w, padding[:entry.palettePadding]); err != nil {
				return err
			}
			if err := writeChunk(w, entry.palette); err != nil {
				return err
			}
		}
		if err := writeChunk(w, padding[:entry.texturePadding]); err != nil {
			return err
		}
		for _, data := range entry.levels {
			if err := writeChunk(w, data); err != nil {
				return err
			}
		}
	}
	return nil
}

func encodeEntry(texture Texture, index int, directory []byte, headerOffset, offset int) (encodedTexture, int, int, error) {
	var entry encodedTexture
	size, sampler, payloadSize, err := validateTexture(texture)
	if err != nil {
		return entry, 0, 0, err
	}
	if _, err := imagelimit.Add(offset, payloadSize); err != nil {
		return entry, 0, 0, err
	}
	entry.levels, entry.palette, err = encodeTexturePixels(texture.Format, texture.PaletteFormat, texture.Levels)
	if err != nil {
		return entry, 0, 0, err
	}

	descriptor := directory[fileHeaderSize+index*descriptorSize:][:descriptorSize]
	binary.BigEndian.PutUint32(descriptor[:4], uint32(headerOffset))
	header := directory[headerOffset:][:textureHeaderSize]
	headerOffset += textureHeaderSize
	if entry.palette != nil {
		binary.BigEndian.PutUint32(descriptor[4:], uint32(headerOffset))
		palHeader := directory[headerOffset:][:paletteHeaderSize]
		headerOffset += paletteHeaderSize

		// GX texture and palette payloads begin on 32-byte boundaries.
		entry.palettePadding = alignmentPadding(offset)
		offset += entry.palettePadding
		entry.palette = append(entry.palette, make([]byte, alignmentPadding(len(entry.palette)))...)
		binary.BigEndian.PutUint16(palHeader[:2], uint16(len(entry.palette)/2))
		binary.BigEndian.PutUint32(palHeader[4:8], uint32(texture.PaletteFormat))
		binary.BigEndian.PutUint32(palHeader[8:12], uint32(offset))
		offset += len(entry.palette)
	}
	entry.texturePadding = alignmentPadding(offset)
	offset += entry.texturePadding
	end, err := imagelimit.Add(offset, payloadSize)
	if err != nil {
		return entry, 0, 0, err
	}
	writeTextureHeader(header, size, texture.Format, sampler, len(texture.Levels)-1, offset)
	return entry, end, headerOffset, nil
}

func validateTexture(texture Texture) (image.Point, Sampler, int, error) {
	var size image.Point
	var sampler Sampler
	if len(texture.Levels) == 0 {
		return size, sampler, 0, errors.New("missing texture image")
	}
	size, err := gxSize(texture.Levels[0])
	if err != nil {
		return size, sampler, 0, err
	}
	mips := len(texture.Levels) - 1
	if err := validateMipCount(size, mips); err != nil {
		return size, sampler, 0, err
	}
	indexed := texture.Format.paletteLimit() > 0
	if indexed && texture.PaletteFormat > PaletteRGB5A3 {
		return size, sampler, 0, fmt.Errorf("unsupported TPL palette format %s", texture.PaletteFormat)
	}
	const (
		filterLinear        = 1
		filterLinearMipNear = 3
		filterLinearMipLin  = 5
	)
	sampler = Sampler{MinFilter: filterLinear, MagFilter: filterLinear}
	if mips > 0 {
		sampler.MinFilter = filterLinearMipLin
		if indexed {
			sampler.MinFilter = filterLinearMipNear
		}
	}
	if texture.Sampler != nil {
		sampler = *texture.Sampler
		if err := validateSampler(sampler, size, mips, indexed); err != nil {
			return size, sampler, 0, err
		}
	}

	var payload int
	for i, level := range texture.Levels {
		got, err := gxSize(level)
		if err != nil {
			return size, sampler, 0, fmt.Errorf("mip level %d: %w", i, err)
		}
		w, h := mipSize(size.X, size.Y, i)
		if got != image.Pt(w, h) {
			return size, sampler, 0, fmt.Errorf("mip level %d must be %d×%d pixels", i, w, h)
		}
		n, err := texture.Format.byteSize(w, h)
		if err != nil {
			return size, sampler, 0, err
		}
		payload += n // GX dimension and mip count limits bound this sum.
	}
	return size, sampler, payload, nil
}

func gxSize(img image.Image) (image.Point, error) {
	if img == nil || (reflect.ValueOf(img).Kind() == reflect.Pointer && reflect.ValueOf(img).IsNil()) {
		return image.Point{}, errors.New("missing texture image")
	}
	size := img.Bounds().Size()
	if size.X < 1 || size.Y < 1 || size.X > maxGXDimension || size.Y > maxGXDimension {
		return size, fmt.Errorf("TPL export dimensions must be 1–%d pixels per axis", maxGXDimension)
	}
	return size, nil
}

func validateMipCount(size image.Point, mips int) error {
	limit := maxMipLevel(size.X, size.Y)
	if mips < 0 || mips > limit {
		return fmt.Errorf("TPL mipmap count must be 0–%d for %d×%d pixels", limit, size.X, size.Y)
	}
	if mips > 0 && (!powerOfTwo(size.X) || !powerOfTwo(size.Y)) {
		return errors.New("TPL mipmaps require power-of-two dimensions")
	}
	return nil
}

func powerOfTwo(n int) bool { return n&(n-1) == 0 }

func validateSampler(s Sampler, size image.Point, mips int, indexed bool) error {
	if s.WrapS > 2 || s.WrapT > 2 || (s.WrapS != 0 && !powerOfTwo(size.X)) || (s.WrapT != 0 && !powerOfTwo(size.Y)) {
		return errors.New("invalid GX wrap mode for these texture dimensions")
	}
	if s.MagFilter > 1 || s.MinFilter > 5 || (mips == 0 && s.MinFilter > 1) || (indexed && s.MinFilter > 3) {
		return errors.New("invalid GX texture filter for these mip levels")
	}
	bias := float64(s.LODBias)
	if int(s.MinLOD) > mips || math.IsNaN(bias) || math.IsInf(bias, 0) {
		return errors.New("invalid GX texture LOD settings")
	}
	return nil
}

func alignmentPadding(offset int) int { return -offset & (tileAlignment - 1) }

func writeTextureHeader(dst []byte, size image.Point, format PixelFormat, sampler Sampler, maxLOD, offset int) {
	binary.BigEndian.PutUint16(dst[:2], uint16(size.Y))
	binary.BigEndian.PutUint16(dst[2:4], uint16(size.X))
	binary.BigEndian.PutUint32(dst[4:8], uint32(format))
	binary.BigEndian.PutUint32(dst[8:12], uint32(offset))
	binary.BigEndian.PutUint32(dst[12:16], sampler.WrapS)
	binary.BigEndian.PutUint32(dst[16:20], sampler.WrapT)
	binary.BigEndian.PutUint32(dst[20:24], sampler.MinFilter)
	binary.BigEndian.PutUint32(dst[24:28], sampler.MagFilter)
	binary.BigEndian.PutUint32(dst[28:32], math.Float32bits(sampler.LODBias))
	if sampler.EdgeLOD {
		dst[32] = 1
	}
	dst[33], dst[34] = sampler.MinLOD, byte(maxLOD)
}

func writeChunk(w io.Writer, p []byte) error {
	if len(p) == 0 {
		return nil
	}
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}
