// Package jpegxr decodes JPEG XR, HD Photo and Windows Media Photo images.
// For page-specific metadata edits, see
// [github.com/rabenauge/picsetgo/metadata/jpegxr].
package jpegxr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Decoder implements Picsetgo's byte-based JPEG XR decoder.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "jpegxr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 32, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "JPEG XR / HD Photo / Windows Media Photo (first image)",
		Extensions:  []string{".jxr", ".wdp", ".hdp"},
		MimeTypes:   []string{"image/jxr", "image/vnd.ms-photo"},
	}
}

func (Decoder) Match(data []byte) bool { return matchContainer(data) }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// Decode reads the first JPEG XR image and preserves Picsetgo metadata in the
// returned *picsetgo.Image. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	c, err := readContainer(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return d.decodePage(data, c, limits)
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	pages, err := collectionindex.Pages(data, binary.LittleEndian)
	if err != nil {
		return nil, err
	}
	out := make([]picsetgo.CollectionEntry, len(pages))
	for i, r := range pages {
		c, err := readContainer(r, int64(len(data)))
		if err != nil {
			return nil, err
		}
		cfg := c.config()
		out[i] = picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPage, SourceIndex: i, Width: cfg.Width, Height: cfg.Height}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return d.decodePage(data, c, l) }}
	}
	return out, nil
}

func (d Decoder) decodePage(data []byte, c container, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	primary := data[c.primary.start:c.primary.end]
	header, err := readCodestream(bytes.NewReader(primary))
	if err != nil {
		return nil, fmt.Errorf("JPEG XR image codestream: %w", err)
	}
	format := c.format
	separateAlpha := c.alpha.end != 0
	if separateAlpha {
		format.alpha = false
		format.preserveAlpha = true
	}
	if err := c.checkCodestream(header, format); err != nil {
		return nil, err
	}

	var alphaData []byte
	var alphaHeader streamHeader
	alphaFormat := pixelFormat{name: "separate alpha plane", depth: format.depth, gray: true}
	if separateAlpha {
		alphaData = data[c.alpha.start:c.alpha.end]
		alphaHeader, err = readCodestream(bytes.NewReader(alphaData))
		if err != nil {
			return nil, fmt.Errorf("JPEG XR separate alpha codestream: %w", err)
		}
		if alphaHeader.alpha {
			return nil, fmt.Errorf("%w: separate alpha codestream with the alpha flag set", ErrUnsupported)
		}
		if alphaHeader.width != c.width || alphaHeader.height != c.height || alphaHeader.depth != format.depth || alphaHeader.outputColor != yOnly {
			return nil, errors.New("JPEG XR separate alpha codestream disagrees with the image directory")
		}
		if c.alphaBands >= 0 && c.alphaBands != alphaHeader.bands {
			return nil, errors.New("JPEG XR separate alpha band presence disagrees with the image directory")
		}
	}

	primaryBytes, err := c.checkOutputMemory(len(data), separateAlpha, limits)
	if err != nil {
		return nil, err
	}
	img, err := decodeCodestream(primary, header, format, len(data))
	if err != nil {
		return nil, fmt.Errorf("JPEG XR image codestream: %w", err)
	}
	if separateAlpha {
		alpha, err := decodeCodestream(alphaData, alphaHeader, alphaFormat, len(data)+primaryBytes)
		if err != nil {
			return nil, fmt.Errorf("JPEG XR separate alpha codestream: %w", err)
		}
		if err := mergeAlpha(img, alpha); err != nil {
			return nil, err
		}
	}
	if c.format.premultiplied {
		clampAssociated(img)
	}
	img, err = orient(img, c.orientation)
	if err != nil {
		return nil, err
	}

	alphaMode := "none"
	if separateAlpha {
		alphaMode = "separate"
	} else if header.alpha {
		alphaMode = "interleaved"
	}
	sampleType := "unsigned_integer"
	var warnings []string
	if c.format.floatingPoint() {
		sampleType = "float"
		warnings = []string{"JPEG XR image.Image color operations expose an SDR preview. Native samples remain available in *jpegxr.FloatImage."}
	}
	layout := "spatial"
	if header.frequency {
		layout = "frequency"
	}
	return &picsetgo.Image{
		Image:    img,
		Format:   d.Format(),
		Warnings: warnings,
		Meta: map[string]any{
			"width":               img.Bounds().Dx(),
			"height":              img.Bounds().Dy(),
			"source_width":        c.width,
			"source_height":       c.height,
			"pixel_format":        c.format.name,
			"bit_depth":           c.format.bitDepth(),
			"sample_type":         sampleType,
			"alpha_mode":          alphaMode,
			"premultiplied_alpha": c.format.premultiplied,
			"orientation":         c.orientation,
			"layout":              layout,
			"overlap":             header.overlap,
			"bands_present":       header.bands,
			"scaled_arithmetic":   header.scaled,
			"tile_columns":        len(header.tileX) - 1,
			"tile_rows":           len(header.tileY) - 1,
			"internal_color":      header.colorFormat,
			"container_version":   c.version,
		},
	}, nil
}

func (c container) checkCodestream(h streamHeader, format pixelFormat) error {
	if h.width != c.width || h.height != c.height {
		return fmt.Errorf("JPEG XR codestream dimensions %dx%d disagree with directory dimensions %dx%d", h.width, h.height, c.width, c.height)
	}
	if !format.matchesDepth(h.depth) || h.alpha != format.alpha || h.outputColor != format.outputColor() {
		return errors.New("JPEG XR codestream format disagrees with the image directory")
	}
	// Some encoders predate the premultiplication flag. The GUID still
	// indicates associated alpha when that bit is zero.
	if h.alpha && h.premultiplied && !format.premultiplied {
		return errors.New("JPEG XR premultiplied codestream disagrees with the image directory")
	}
	if c.imageBands >= 0 && c.imageBands != h.bands {
		return errors.New("JPEG XR codestream band presence disagrees with the image directory")
	}
	if h.alpha && c.alphaBands >= 0 && c.alphaBands != h.alphaPlane.bands {
		return errors.New("JPEG XR alpha band presence disagrees with the image directory")
	}
	return nil
}

func (c container) checkOutputMemory(inputBytes int, separateAlpha bool, limits picsetgo.DecodeLimits) (int, error) {
	sampleBytes := c.format.sampleBytes()
	primaryBytes, err := imagelimit.Bytes(c.width, c.height, c.format.imageChannels(), sampleBytes)
	if err != nil {
		return 0, err
	}
	additionalBytes := 0
	if c.orientation != 0 {
		additionalBytes = primaryBytes // Both orientations coexist during the copy.
	} else if separateAlpha {
		additionalBytes = c.width * c.height * sampleBytes
	}
	if err := limits.CheckBytes(int64(primaryBytes) + int64(additionalBytes)); err != nil {
		return 0, err
	}
	if _, err := imagelimit.Add(inputBytes, primaryBytes, additionalBytes); err != nil {
		return 0, fmt.Errorf("JPEG XR output memory: %w", err)
	}
	return primaryBytes, nil
}

// mergeAlpha writes the independent grayscale plane into the primary image
// without passing samples through color conversion or losing transparent RGB.
func mergeAlpha(img, alpha image.Image) error {
	if dst, ok := img.(*FloatImage); ok {
		src, ok := alpha.(*FloatImage)
		if !ok || src.Rect != dst.Rect || src.Channels != 1 || dst.Channels != 4 {
			return errors.New("invalid JPEG XR floating-point alpha image layout")
		}
		for y := 0; y < src.Rect.Dy(); y++ {
			for x := 0; x < src.Rect.Dx(); x++ {
				dst.Pix[y*dst.Stride+x*4+3] = src.Pix[y*src.Stride+x]
			}
		}
		return nil
	}
	dst, ok := imagePixels(img)
	src, alphaOK := imagePixels(alpha)
	if !ok || !alphaOK || src.rect != dst.rect || dst.pixelSize != 4*src.pixelSize {
		return errors.New("invalid JPEG XR alpha image layout")
	}
	width, height := src.rect.Dx(), src.rect.Dy()
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			from := y*src.stride + x*src.pixelSize
			to := y*dst.stride + x*dst.pixelSize + 3*src.pixelSize
			copy(dst.pix[to:to+src.pixelSize], src.pix[from:from+src.pixelSize])
		}
	}
	return nil
}

// Independent loss in the color and alpha planes can make an associated
// component exceed alpha. The Go RGBA models require components within alpha.
func clampAssociated(img image.Image) {
	switch dst := img.(type) {
	case *image.RGBA:
		for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
			row := dst.Pix[dst.PixOffset(dst.Rect.Min.X, y):][:dst.Rect.Dx()*4]
			for i := 0; i < len(row); i += 4 {
				for j := 0; j < 3; j++ {
					row[i+j] = min(row[i+j], row[i+3])
				}
			}
		}
	case *image.RGBA64:
		for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
			row := dst.Pix[dst.PixOffset(dst.Rect.Min.X, y):][:dst.Rect.Dx()*8]
			for i := 0; i < len(row); i += 8 {
				a := binary.BigEndian.Uint16(row[i+6:])
				for j := 0; j < 6; j += 2 {
					channel := row[i+j:]
					binary.BigEndian.PutUint16(channel, min(binary.BigEndian.Uint16(channel), a))
				}
			}
		}
	}
}

type pixelView struct {
	pix       []byte
	stride    int
	rect      image.Rectangle
	pixelSize int
}

func imagePixels(img image.Image) (pixelView, bool) {
	switch img := img.(type) {
	case *image.Gray:
		return pixelView{img.Pix, img.Stride, img.Rect, 1}, true
	case *image.Gray16:
		return pixelView{img.Pix, img.Stride, img.Rect, 2}, true
	case *image.CMYK:
		return pixelView{img.Pix, img.Stride, img.Rect, 4}, true
	case *image.NRGBA:
		return pixelView{img.Pix, img.Stride, img.Rect, 4}, true
	case *image.RGBA:
		return pixelView{img.Pix, img.Stride, img.Rect, 4}, true
	case *image.NRGBA64:
		return pixelView{img.Pix, img.Stride, img.Rect, 8}, true
	case *image.RGBA64:
		return pixelView{img.Pix, img.Stride, img.Rect, 8}, true
	default:
		return pixelView{}, false
	}
}

func orient(img image.Image, orientation int) (image.Image, error) {
	if orientation == 0 {
		return img, nil
	}
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	w, h := width, height
	if orientation&4 != 0 {
		w, h = height, width
	}
	rect := image.Rect(0, 0, w, h)
	if src, ok := img.(*FloatImage); ok {
		dst := newFloatImage(rect, src.Channels, src.Premultiplied)
		reorientPixels(dst.Pix, src.Pix, dst.Stride, src.Stride, src.Channels, width, height, w, h, orientation)
		return dst, nil
	}
	src, ok := imagePixels(img)
	if !ok {
		return nil, fmt.Errorf("%w: JPEG XR orientation of %T", ErrUnsupported, img)
	}
	var out image.Image
	switch img.(type) {
	case *image.Gray:
		out = image.NewGray(rect)
	case *image.Gray16:
		out = image.NewGray16(rect)
	case *image.CMYK:
		out = image.NewCMYK(rect)
	case *image.NRGBA:
		out = image.NewNRGBA(rect)
	case *image.RGBA:
		out = image.NewRGBA(rect)
	case *image.NRGBA64:
		out = image.NewNRGBA64(rect)
	case *image.RGBA64:
		out = image.NewRGBA64(rect)
	}
	dst, _ := imagePixels(out)
	reorientPixels(dst.pix, src.pix, dst.stride, src.stride, src.pixelSize, width, height, w, h, orientation)
	return out, nil
}

func reorientPixels[T byte | float32](dst, src []T, dstStride, srcStride, pixelSize, width, height, w, h, orientation int) {
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dx, dy := x, y
			if orientation&4 != 0 {
				dx, dy = height-1-y, x
			}
			if orientation&2 != 0 {
				dx = w - 1 - dx
			}
			if orientation&1 != 0 {
				dy = h - 1 - dy
			}
			from := y*srcStride + x*pixelSize
			to := dy*dstStride + dx*pixelSize
			copy(dst[to:to+pixelSize], src[from:from+pixelSize])
		}
	}
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
