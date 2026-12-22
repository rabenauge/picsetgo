// Package ktx2 reads and writes Khronos KTX 2.0 textures.
// For texture layout inspection and key/value edits, see
// [github.com/rabenauge/picsetgo/metadata/ktx].
package ktx2

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Magic is the complete KTX 2.0 file identifier.
const Magic = "\xabKTX 20\xbb\r\n\x1a\n"

// Decoder reads the base mipmap from a single 2D KTX2 texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ktx2" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "ktx2", Description: "Khronos KTX 2.0 textures with BC1–BC7, ETC2, EAC, ASTC LDR, PVRTC1/2, Basis Universal ETC1S/UASTC and mipmaps",
		Extensions: []string{".ktx2"}, MimeTypes: []string{"image/ktx2"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

func (Decoder) MatchReaderAtPrefix(prefix []byte) bool { return string(prefix) == Magic[:4] }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return decodeMip(bytes.NewReader(data), int64(len(data)), 0)
}

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var magic [len(Magic)]byte
	if _, err := r.ReadAt(magic[:], 0); err != nil || !d.MatchSignature(magic[:]) {
		return nil, false, nil
	}
	if size > imagelimit.MaxBytes {
		return nil, true, imagelimit.ErrInputTooLarge
	}
	img, err := decodeMip(io.NewSectionReader(r, 0, size), size, 0)
	return img, true, err
}

// Decode reads the base mipmap and returns a *picsetgo.Image.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeMipLevel(r, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeMipLevel reads the given zero-based mipmap. Level zero is the largest
// image. Seekable inputs skip other levels. The caller owns the reader.
func DecodeMipLevel(r io.Reader, level int) (*picsetgo.Image, error) {
	img, err := decodeMipReader(r, level)
	if err != nil && !errors.Is(err, imagelimit.ErrInputTooLarge) {
		err = &picsetgo.DecodeError{Format: "ktx2", Err: err}
	}
	return img, err
}

func decodeMipReader(r io.Reader, level int) (*picsetgo.Image, error) {
	if r == nil {
		return nil, errors.New("picsetgo: nil reader")
	}
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if section != nil {
		return decodeMip(section, section.Size(), level)
	}
	return decodeMip(r, -1, level)
}

// DecodeConfig reads the header, level index and, for universal textures,
// the data format descriptor. It stops before the raster.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	if h.vkFormat == 0 {
		if _, err := h.readDescriptor(r); err != nil {
			return image.Config{}, err
		}
	}
	model := color.NRGBAModel
	if h.format.hdr() {
		model = color.NRGBA64Model
	}
	return image.Config{ColorModel: model, Width: h.mips[0].Width, Height: h.mips[0].Height}, nil
}

func decodeMip(r io.Reader, size int64, level int) (*picsetgo.Image, error) {
	// Keep forward-only streams under the same input cap as seekable sources.
	var stream *io.LimitedReader
	if size < 0 {
		stream = &io.LimitedReader{R: r, N: imagelimit.MaxBytes + 1}
		r = stream
	}
	h, err := readHeader(r)
	if err != nil {
		return nil, err
	}
	if level < 0 || level >= len(h.mips) {
		return nil, fmt.Errorf("KTX2 mipmap level %d out of range (file has %d levels)", level, len(h.mips))
	}
	end := h.mips[0].offset + h.mips[0].length
	if size >= 0 && end > size {
		return nil, errors.New("truncated KTX2 mip level data")
	}
	display, err := h.readDisplayMetadata(r)
	if err != nil {
		return nil, err
	}
	if h.scheme == supercompressionBasis {
		if err := h.readBasisGlobal(r, display.basisChannels); err != nil {
			return nil, fmt.Errorf("invalid KTX2 BasisLZ global data: %w", err)
		}
	}
	mip := h.mips[level]
	skip := mip.offset - h.metadataEnd()
	if seeker, ok := r.(io.Seeker); ok {
		if _, err := seeker.Seek(mip.offset, io.SeekStart); err != nil {
			return nil, err
		}
	} else if _, err := io.CopyN(io.Discard, r, skip); err != nil {
		return nil, fmt.Errorf("skip to KTX2 mipmap %d: %w", level, err)
	}
	img, err := h.decodeLevel(r, mip, display)
	if err != nil {
		return nil, fmt.Errorf("decode KTX2 mipmap %d: %w", level, err)
	}
	if stream != nil {
		if _, err := io.Copy(io.Discard, stream); err != nil {
			return nil, err
		}
		if stream.N == 0 {
			return nil, imagelimit.ErrInputTooLarge
		}
		if imagelimit.MaxBytes+1-stream.N < end {
			return nil, errors.New("truncated KTX2 mip level data")
		}
	}
	return h.result(img, level, display), nil
}

func (h textureHeader) result(img image.Image, level int, display displayMetadata) *picsetgo.Image {
	mips := make([]MipLevelInfo, len(h.mips))
	for i, mip := range h.mips {
		mips[i] = mip.MipLevelInfo
	}
	mip := mips[level]
	meta := map[string]any{
		"width": mip.Width, "height": mip.Height, "mipmapLevel": level,
		"mipmapCount": len(mips), "mipmapLevels": mips,
		"vkFormat": "VK_FORMAT_" + h.format.name, "vkFormatValue": h.vkFormat,
		"supercompression": supercompressionName[h.scheme], "sRGB": display.srgb,
		"linearBT709": display.linearBT709,
		"orientation": display.orientation, "swizzle": display.swizzle,
		"premultipliedAlpha": display.premultiplied,
	}
	if h.vkFormat == 0 {
		meta["pixelFormat"] = "UASTC"
		if h.scheme == supercompressionBasis {
			meta["pixelFormat"] = "ETC1S"
		}
	}
	var warnings []string
	if h.format.hdr() {
		warnings = append(warnings, "KTX2 BC6H image.Image output is an SDR preview. Native HDR samples are available in *ktx2.FloatImage.")
	}
	if level == 0 && len(mips) > 1 {
		warnings = append(warnings, fmt.Sprintf("KTX2 contains %d mipmap levels. Using the base mipmap.", len(mips)))
	}
	return &picsetgo.Image{Image: img, Format: "ktx2", Meta: meta, Warnings: warnings}
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out []picsetgo.CollectionEntry
	for i, m := range h.mips {
		out = append(out, collectionindex.Level(i, m.Width, m.Height, func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			if h.format.hdr() {
				if err := l.CheckRaster(m.Width, m.Height, 16); err != nil {
					return nil, err
				}
			}
			return decodeMip(bytes.NewReader(data), int64(len(data)), i)
		}))
	}
	return out, nil
}
