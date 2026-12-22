// Package jpeg imports and exports JPEG images using Go's standard library.
// For EXIF, XMP, IPTC and comment edits that preserve JPEG scans, see
// [github.com/rabenauge/picsetgo/metadata/jpeg].
package jpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	stdjpeg "image/jpeg"
	"io"
	"iter"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/previewcodec/jpegcodec"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "jpeg" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(true),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "jpeg", Description: "JPEG photograph",
		Extensions: []string{".jpg", ".jpeg"}, MimeTypes: []string{"image/jpeg"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\xff\xd8\xff"))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	if err := limits.CheckRaster(cfg.Width, cfg.Height, 4); err != nil {
		return nil, err
	}
	var planes int64
	for marker, segment := range jpegSegments(data) {
		if marker >= 0xc0 && marker <= 0xc2 {
			planes, err = jpegcodec.PlaneBytes(segment)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if planes == 0 {
		return nil, stdjpeg.FormatError("missing frame header")
	}
	if err := limits.CheckBytes(planes); err != nil {
		return nil, err
	}
	r.Reset(data)
	pixels, err := stdjpeg.Decode(r)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: d.Format(), Meta: map[string]any{
		"width": cfg.Width, "height": cfg.Height,
	}}, nil
}

// Decode reads a JPEG image in its native pixel representation.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the dimensions and color model before allocating pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	cfg, err := jpegcodec.JPEGConfig(r)
	if err != nil {
		return image.Config{}, err
	}
	return cfg, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return stdjpeg.DecodeConfig(bytes.NewReader(data))
}

// PreviewTransform reads the display orientation without decoding pixels or
// retaining the source. Only orientations 5–8 exchange the display axes.
func (Decoder) PreviewTransform(data []byte) (swapAxes bool, transform picsetgo.PreviewTransform) {
	orientation := jpegOrientation(data)
	if orientation == 1 {
		return false, nil
	}
	return orientation >= 5, func(ctx context.Context, src image.Image) (*image.NRGBA, error) {
		return orientJPEG(ctx, src, orientation)
	}
}

// jpegOrientation reads APP1 segments before the first scan. The pixel decoder
// validates the JPEG separately. Unusable metadata defaults to upright.
func jpegOrientation(data []byte) int {
	for marker, segment := range jpegSegments(data) {
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
	}
	return 1
}

func jpegSegments(data []byte) iter.Seq2[byte, []byte] {
	return func(yield func(byte, []byte) bool) {
		if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			return
		}
		for data = data[2:]; len(data) >= 2 && data[0] == 0xff; {
			marker := data[1]
			if marker == 0xff { // padding between markers
				data = data[1:]
				continue
			}
			data = data[2:]
			if marker == 0xda || marker == 0xd9 || len(data) < 2 {
				break
			}
			if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
				continue
			}
			length := int(binary.BigEndian.Uint16(data))
			if length < 2 || length > len(data) {
				break
			}
			segment := data[2:length]
			if !yield(marker, segment) {
				return
			}
			data = data[length:]
		}
	}
}

// Only the first image directory describes the full-size picture. The linked
// thumbnail directory and private maker notes can carry different orientations.
func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := order.Uint32(data[4:8])
	if order.Uint16(data[2:4]) != 42 || offset < 8 || offset > uint32(len(data)-2) {
		return 1
	}
	directory := data[offset:]
	count := int(order.Uint16(directory))
	entries := directory[2:]
	if count > len(entries)/12 {
		return 1
	}
	for i := 0; i < count; i++ {
		entry := entries[i*12:][:12]
		if order.Uint16(entry) == 0x0112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			value := int(order.Uint16(entry[8:]))
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}

func orientJPEG(ctx context.Context, src image.Image, orientation int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	width, height := src.Bounds().Dx(), src.Bounds().Dy()
	if err := (picsetgo.DecodeLimits{}).CheckRaster(width, height, 4); err != nil {
		return nil, err
	}
	w, h := float64(width), float64(height)
	// Map source pixel boundaries to display coordinates without interpolation.
	transforms := [...]f64.Aff3{
		2: {-1, 0, w, 0, 1, 0},  // mirror horizontally
		3: {-1, 0, w, 0, -1, h}, // rotate 180°
		4: {1, 0, 0, 0, -1, h},  // mirror vertically
		5: {0, 1, 0, 1, 0, 0},   // transpose
		6: {0, -1, h, 1, 0, 0},  // rotate clockwise
		7: {0, -1, h, -1, 0, w}, // transverse
		8: {0, 1, 0, -1, 0, w},  // rotate counterclockwise
	}
	transform := transforms[orientation]
	origin := src.Bounds().Min
	transform[2] -= transform[0]*float64(origin.X) + transform[1]*float64(origin.Y)
	transform[5] -= transform[3]*float64(origin.X) + transform[4]*float64(origin.Y)
	if orientation >= 5 {
		width, height = height, width
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	// JPEG is opaque, so the optimized RGBA renderer can write directly into
	// the NRGBA display buffer. Work in bands so navigation can cancel a turn.
	dst := &image.RGBA{Pix: result.Pix, Stride: result.Stride, Rect: result.Rect}
	for y := 0; y < height; y += 32 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		band := dst.SubImage(image.Rect(0, y, width, min(y+32, height))).(*image.RGBA)
		draw.NearestNeighbor.Transform(band, transform, src, src.Bounds(), draw.Src, nil)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// CollectionEntries exposes JPEG-compressed EXIF IFD1 thumbnails.
func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	cfg, err := d.ImageConfig(data)
	if err != nil {
		return nil, err
	}
	out := []picsetgo.CollectionEntry{{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Width: cfg.Width, Height: cfg.Height}}}
	for marker, p := range jpegSegments(data) {
		if marker != 0xe1 || !bytes.HasPrefix(p, []byte("Exif\x00\x00")) {
			continue
		}
		b := thumbnailJPEG(p[6:])
		if b == nil {
			continue
		}
		small, err := d.ImageConfig(b)
		if err != nil {
			continue
		}
		if len(out) == picsetgo.MaxCollectionEntries {
			return nil, picsetgo.ErrDecodeLimit
		}
		out = append(out, picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPreview, SourceIndex: len(out) - 1, Name: "EXIF thumbnail", Width: small.Width, Height: small.Height}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return d.DecodeLimited(b, l) }})
	}
	return out, nil
}

func thumbnailJPEG(b []byte) []byte {
	if len(b) < 8 {
		return nil
	}
	var order binary.ByteOrder
	switch string(b[:4]) {
	case "II\x2a\x00":
		order = binary.LittleEndian
	case "MM\x00\x2a":
		order = binary.BigEndian
	default:
		return nil
	}
	off := order.Uint32(b[4:])
	for i := range 2 {
		if off < 8 || off > uint32(len(b)-6) {
			return nil
		}
		count := uint32(order.Uint16(b[off:]))
		end := off + 2 + count*12
		if end > uint32(len(b)-4) {
			return nil
		}
		if i == 0 {
			off = order.Uint32(b[end:])
			continue
		}
		var start, size uint32
		for j := off + 2; j < end; j += 12 {
			row := b[j:]
			if order.Uint16(row[2:]) != 4 || order.Uint32(row[4:]) != 1 {
				continue
			}
			switch order.Uint16(row) {
			case 513:
				start = order.Uint32(row[8:])
			case 514:
				size = order.Uint32(row[8:])
			}
		}
		if start >= 8 && uint64(start)+uint64(size) <= uint64(len(b)) {
			return b[start : start+size]
		}
	}
	return nil
}
