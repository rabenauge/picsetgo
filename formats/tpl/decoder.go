package tpl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decoder reads the first texture at its largest mip level.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "tpl" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "tpl", Description: "GameCube/Wii Texture Palette Library",
		Extensions: []string{".tpl"}, MimeTypes: []string{"image/x-nintendo-tpl"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte(magic))
}

func (d Decoder) MatchReaderAtPrefix(prefix []byte) bool { return d.MatchSignature(prefix) }

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	archive, err := openBytes(data)
	if err != nil {
		return nil, err
	}
	return archive.Decode(0, 0)
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	archive, err := openArchive(r, size)
	if err != nil {
		return nil, d.MatchSignature(archive.prefix[:]), err
	}
	img, err := archive.Decode(0, 0)
	return img, true, err
}

// Sampler contains the texture's GX sampling parameters. The largest
// stored mip level is derived separately from the number of image levels.
type Sampler struct {
	WrapS, WrapT         uint32
	MinFilter, MagFilter uint32
	LODBias              float32
	EdgeLOD              bool
	MinLOD               uint8
}

// TextureInfo describes one entry in a TPL archive. MipmapCount includes
// the original image. PaletteEntries is zero for nonindexed textures.
type TextureInfo struct {
	Width, Height  int
	Format         PixelFormat
	PaletteFormat  PaletteFormat
	PaletteEntries int
	MipmapCount    int
	Sampler        Sampler
}

// Archive provides random access to the textures and mip levels in a TPL.
// Seekable sources stay borrowed and must remain open while the archive is in use.
type Archive struct {
	r      io.ReaderAt
	memory []byte
	size   int64
	table  int64
	count  int
	prefix [4]byte
}

// Open reads a TPL header and validates the texture table. Seekable
// inputs allow direct reads of a selected texture or mip level.
func Open(r io.Reader) (*Archive, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if section != nil {
		archive, err := openArchive(section, section.Size())
		if err != nil {
			return nil, err
		}
		return &archive, nil
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	archive, err := openBytes(data)
	if err != nil {
		return nil, err
	}
	return &archive, nil
}

func openBytes(data []byte) (Archive, error) {
	archive, err := openArchive(bytes.NewReader(data), int64(len(data)))
	archive.memory = data
	return archive, err
}

func openArchive(r io.ReaderAt, size int64) (Archive, error) {
	archive := Archive{r: r, size: size}
	if size > imagelimit.MaxBytes {
		return archive, imagelimit.ErrInputTooLarge
	}
	var header [fileHeaderSize]byte
	// A valid four-byte signature still identifies a truncated TPL.
	n, err := r.ReadAt(header[:], 0)
	copy(archive.prefix[:], header[:])
	if n < len(magic) || string(header[:len(magic)]) != magic {
		return archive, errors.New("missing TPL magic number")
	}
	if err != nil {
		return archive, fmt.Errorf("TPL header: %w", err)
	}
	count := int64(binary.BigEndian.Uint32(header[4:]))
	table := int64(binary.BigEndian.Uint32(header[8:]))
	if count == 0 || table < fileHeaderSize || !archive.contains(table, count*descriptorSize) {
		return archive, errors.New("invalid or truncated TPL texture table")
	}
	archive.count, archive.table = int(count), table
	return archive, nil
}

func (a *Archive) contains(offset, length int64) bool {
	return offset >= 0 && length >= 0 && offset <= a.size-length
}

func (a *Archive) readAt(dst []byte, offset int64) error {
	if !a.contains(offset, int64(len(dst))) {
		return io.ErrUnexpectedEOF
	}
	_, err := a.r.ReadAt(dst, offset)
	return err
}

func (a *Archive) payload(offset int64, size int) ([]byte, error) {
	if offset < fileHeaderSize || !a.contains(offset, int64(size)) {
		return nil, io.ErrUnexpectedEOF
	}
	if a.memory != nil {
		return a.memory[offset : offset+int64(size)], nil
	}
	raw := make([]byte, size)
	if err := a.readAt(raw, offset); err != nil {
		return nil, err
	}
	return raw, nil
}

// TextureCount reports the number of independent textures.
func (a *Archive) TextureCount() int { return a.count }

type textureLayout struct {
	TextureInfo
	dataOffset    int64
	paletteOffset int64
}

// TextureInfo describes the selected zero-based texture without decoding pixels.
func (a *Archive) TextureInfo(index int) (TextureInfo, error) {
	layout, err := a.textureLayout(index)
	return layout.TextureInfo, err
}

func (a *Archive) textureLayout(index int) (textureLayout, error) {
	var layout textureLayout
	if index < 0 || index >= a.count {
		return layout, fmt.Errorf("TPL texture index %d is outside 0–%d", index, a.count-1)
	}
	var descriptor [descriptorSize]byte
	if err := a.readAt(descriptor[:], a.table+int64(index)*descriptorSize); err != nil {
		return layout, fmt.Errorf("TPL descriptor %d: %w", index, err)
	}
	offset := int64(binary.BigEndian.Uint32(descriptor[:4]))
	if offset < fileHeaderSize {
		return layout, errors.New("invalid TPL texture header offset")
	}
	var header [textureHeaderSize]byte
	if err := a.readAt(header[:], offset); err != nil {
		return layout, fmt.Errorf("TPL texture header %d: %w", index, err)
	}
	info := &layout.TextureInfo
	info.Height, info.Width = int(binary.BigEndian.Uint16(header[:2])), int(binary.BigEndian.Uint16(header[2:4]))
	if err := imagelimit.Dimensions(info.Width, info.Height); err != nil {
		return layout, err
	}
	info.Format = PixelFormat(binary.BigEndian.Uint32(header[4:8]))
	if _, _, n := info.Format.layout(); n == 0 {
		return layout, fmt.Errorf("unsupported TPL pixel format %s", info.Format)
	}
	info.MipmapCount = int(header[34]) + 1
	if int(header[34]) > maxMipLevel(info.Width, info.Height) || header[33] > header[34] {
		return layout, errors.New("invalid TPL mipmap range")
	}
	info.Sampler = Sampler{
		WrapS: binary.BigEndian.Uint32(header[12:16]), WrapT: binary.BigEndian.Uint32(header[16:20]),
		MinFilter: binary.BigEndian.Uint32(header[20:24]), MagFilter: binary.BigEndian.Uint32(header[24:28]),
		LODBias: math.Float32frombits(binary.BigEndian.Uint32(header[28:32])), EdgeLOD: header[32] != 0, MinLOD: header[33],
	}
	layout.dataOffset = int64(binary.BigEndian.Uint32(header[8:12]))
	if layout.dataOffset < fileHeaderSize {
		return layout, errors.New("invalid TPL texture data offset")
	}
	if limit := info.Format.paletteLimit(); limit != 0 {
		offset := int64(binary.BigEndian.Uint32(descriptor[4:]))
		if offset < fileHeaderSize {
			return layout, errors.New("missing TPL palette header for indexed texture")
		}
		var header [paletteHeaderSize]byte
		if err := a.readAt(header[:], offset); err != nil {
			return layout, fmt.Errorf("TPL palette header: %w", err)
		}
		info.PaletteEntries = int(binary.BigEndian.Uint16(header[:2]))
		info.PaletteFormat = PaletteFormat(binary.BigEndian.Uint32(header[4:8]))
		layout.paletteOffset = int64(binary.BigEndian.Uint32(header[8:12]))
		if info.PaletteEntries == 0 || info.PaletteEntries > limit {
			return layout, fmt.Errorf("invalid TPL palette size %d for %s", info.PaletteEntries, info.Format)
		}
	}
	return layout, nil
}

// Decode reads the chosen zero-based texture and mip level.
func (a *Archive) Decode(index, level int) (*picsetgo.Image, error) {
	layout, err := a.textureLayout(index)
	if err != nil {
		return nil, err
	}
	if level < 0 || level >= layout.MipmapCount {
		return nil, fmt.Errorf("TPL mip level %d is outside 0–%d", level, layout.MipmapCount-1)
	}
	offset := layout.dataOffset
	for i := range level {
		w, h := mipSize(layout.Width, layout.Height, i)
		size, err := layout.Format.byteSize(w, h)
		if err != nil {
			return nil, err
		}
		offset += int64(size)
	}
	w, h := mipSize(layout.Width, layout.Height, level)
	if _, err := imagelimit.Bytes(w, h, 4); err != nil {
		return nil, err
	}
	size, err := layout.Format.byteSize(w, h)
	if err != nil {
		return nil, err
	}
	data, err := a.payload(offset, size)
	if err != nil {
		return nil, fmt.Errorf("TPL texture %d mip level %d: %w", index, level, err)
	}
	var palette []color.NRGBA
	if layout.PaletteEntries != 0 {
		raw, err := a.payload(layout.paletteOffset, layout.PaletteEntries*2)
		if err != nil {
			return nil, fmt.Errorf("TPL palette: %w", err)
		}
		palette, err = gxtexture.DecodePalette(gxtexture.PaletteFormat(layout.PaletteFormat), raw)
		if err != nil {
			return nil, err
		}
	}
	pixels, err := gxtexture.DecodePixels(gxtexture.PixelFormat(layout.Format), w, h, data, palette)
	if err != nil {
		return nil, err
	}
	meta := map[string]any{
		"width": w, "height": h, "textureIndex": index, "textureCount": a.count,
		"baseWidth": layout.Width, "baseHeight": layout.Height, "pixelFormat": layout.Format.String(),
		"mipLevel": level, "mipmapCount": layout.MipmapCount,
		"wrapS": layout.Sampler.WrapS, "wrapT": layout.Sampler.WrapT,
		"minFilter": layout.Sampler.MinFilter, "magFilter": layout.Sampler.MagFilter,
		"minLOD": layout.Sampler.MinLOD, "edgeLOD": layout.Sampler.EdgeLOD,
	}
	bias := float64(layout.Sampler.LODBias)
	if !math.IsNaN(bias) && !math.IsInf(bias, 0) {
		meta["lodBias"] = bias
	}
	if layout.PaletteEntries > 0 {
		meta["paletteFormat"], meta["paletteEntries"] = layout.PaletteFormat.String(), layout.PaletteEntries
	}
	return &picsetgo.Image{Image: pixels, Format: "tpl", Meta: meta}, nil
}

// Decode reads texture 0 and mip level 0. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeTexture(r, 0, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeTexture reads the selected texture and mip level from a reader.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	archive, err := Open(r)
	var img *picsetgo.Image
	if err == nil {
		img, err = archive.Decode(index, level)
	}
	if err != nil && !errors.Is(err, picsetgo.ErrInputTooLarge) {
		err = &picsetgo.DecodeError{Format: "tpl", Err: err}
	}
	return img, err
}

// DecodeConfig reports the dimensions and color model of texture 0.
func DecodeConfig(r io.Reader) (image.Config, error) {
	archive, err := Open(r)
	if err != nil {
		return image.Config{}, err
	}
	info, err := archive.TextureInfo(0)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: info.Width, Height: info.Height}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, err := openBytes(data)
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	for i := range a.TextureCount() {
		t, err := a.TextureInfo(i)
		if err != nil {
			return nil, err
		}
		if t.MipmapCount > picsetgo.MaxCollectionEntries-len(entries) {
			return nil, picsetgo.ErrDecodeLimit
		}
		for level := range t.MipmapCount {
			w, h := mipSize(t.Width, t.Height, level)
			info := picsetgo.EntryInfo{Kind: picsetgo.EntryTexture, Width: w, Height: h, SourceIndex: i, Level: level, Name: t.Format.String()}
			if level > 0 {
				info.Kind = picsetgo.EntryMipLevel
			}
			entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
				if err := l.CheckRaster(w, h, 4); err != nil {
					return nil, err
				}
				return a.Decode(i, level)
			}})
		}
	}
	return entries, nil
}
