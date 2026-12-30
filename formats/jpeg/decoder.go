// Package jpeg imports and exports JPEG images, with specialized baseline and progressive 4:2:0 readers.
// For EXIF, XMP, IPTC and comment edits that preserve JPEG scans, see
// [github.com/rabenauge/picsetgo/metadata/jpeg].
package jpeg

import (
	"bytes"
	"context"

	"errors"
	"image"
	stdjpeg "image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/jpeg420"
	"github.com/rabenauge/picsetgo/internal/previewcodec/jpegcodec"
	"github.com/rabenauge/picsetgo/internal/previewscale"
	"github.com/rabenauge/picsetgo/internal/ultrahdr"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

type Decoder struct{}

// AllowsSpecialization lets an indexed MPO file or a JPEG-LS stream take precedence over JPEG.
func (Decoder) AllowsSpecialization() bool { return true }

func (Decoder) Format() string { return "jpeg" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(true),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "jpeg", Description: "JPEG photograph, including Ultra HDR",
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

// Preview reduces ordinary 4:2:0 JPEGs during reconstruction. Preserve
// the full gain map and diagnostics on the Ultra HDR path.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.FullSize || len(data) > imagelimit.MaxBytes {
		return d.DecodeLimited(data, o.Limits())
	}
	if m, err := ultrahdr.Find(ctx, data); err != nil || m != nil {
		return d.DecodeLimited(data, o.Limits())
	}
	img, _, err := decodeRaster(data, o.Limits(), 0, image.Pt(o.MaxWidth, o.MaxHeight))
	return img, err
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	img, planes, err := decodeRaster(data, limits, 0, image.Point{})
	if err != nil {
		return nil, err
	}
	m, err := ultrahdr.Find(context.Background(), data)
	if err != nil {
		img.Warnings = append(img.Warnings, err.Error())
	} else if m != nil {
		gain, _, err := decodeRaster(data[m.Offset:m.Offset+m.Size], limits, planes, image.Point{})
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, err
		}
		if err != nil {
			img.Warnings = append(img.Warnings, "Ultra HDR JPEG: cannot decode gain map: "+err.Error())
		} else {
			img.Image = &UltraHDRImage{Image: img.Image, GainMap: gain.Image, Parameters: *m}
			img.Meta["gainMap"] = *m
			img.Meta["variant"] = "Ultra HDR"
			if !m.UseBaseColorSpace {
				img.Warnings = append(img.Warnings, "Ultra HDR JPEG: linear samples assume matching base and gain map primaries.")
			}
		}
	}
	return img, nil
}

func decodeRaster(data []byte, limits picsetgo.DecodeLimits, retained int64, box image.Point) (*picsetgo.Image, int64, error) {
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	if err != nil {
		return nil, 0, err
	}
	if err := limits.CheckRaster(cfg.Width, cfg.Height, 4); err != nil {
		return nil, 0, err
	}
	var planes int64
	for marker, segment := range exiforient.JPEGSegments(data) {
		if marker >= 0xc0 && marker <= 0xc2 {
			planes, err = jpegcodec.PlaneBytes(segment)
			if err != nil {
				return nil, 0, err
			}
			break
		}
	}
	if planes == 0 {
		return nil, 0, stdjpeg.FormatError("missing frame header")
	}
	if err := limits.CheckBytes(retained + planes); err != nil {
		return nil, 0, err
	}
	var pixels image.Image
	out := previewscale.Fit(image.Pt(cfg.Width, cfg.Height), box)
	if fast := jpeg420.DecodeTo(data, cfg, out); fast != nil {
		pixels = fast
		if fast.Bounds().Dx() < cfg.Width && fast.Bounds().Size() != out {
			pixels = previewscale.Shrink(fast, out)
		}
	} else {
		r.Reset(data)
		pixels, err = stdjpeg.Decode(r)
		if err != nil {
			return nil, 0, err
		}
	}
	return &picsetgo.Image{Image: pixels, Format: "jpeg", Meta: map[string]any{
		"width": cfg.Width, "height": cfg.Height,
	}}, planes, nil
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
	orientation := exiforient.JPEG(data)
	if orientation == 1 {
		return false, nil
	}
	return orientation >= 5, func(ctx context.Context, src image.Image) (*image.NRGBA, error) {
		return orientJPEG(ctx, src, orientation)
	}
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

// CollectionEntries keeps EXIF thumbnail indices stable and appends the Ultra HDR gain map.
func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	cfg, err := d.ImageConfig(data)
	if err != nil {
		return nil, err
	}
	out := []picsetgo.CollectionEntry{{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Width: cfg.Width, Height: cfg.Height}}}
	for marker, p := range exiforient.JPEGSegments(data) {
		if marker != 0xe1 || !bytes.HasPrefix(p, []byte("Exif\x00\x00")) {
			continue
		}
		b, _ := exiforient.ThumbnailJPEG(p[6:])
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
	if m, _ := ultrahdr.Find(context.Background(), data); m != nil {
		if len(out) == picsetgo.MaxCollectionEntries {
			return nil, picsetgo.ErrDecodeLimit
		}
		b := data[m.Offset : m.Offset+m.Size]
		out = append(out, picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryGainMap, Name: "Ultra HDR gain map", Width: m.Width, Height: m.Height}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			img, _, err := decodeRaster(b, l, 0, image.Point{})
			return img, err
		}})
	}
	return out, nil
}
