package picsetgo

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/previewscale"
)

// CompanionRequiredError describes an external resource. The caller owns
// discovery, permissions and I/O. Err preserves the original decoder error.
type CompanionRequiredError struct {
	Extension, Kind string
	Err             error
}

func (e *CompanionRequiredError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return "missing companion " + e.Extension
}

func (e *CompanionRequiredError) Unwrap() error { return e.Err }

// RegisteredPaletteExtensions maps texture suffixes to possible external
// palettes. Callers can avoid caching solely under the texture's timestamp.
// A CompanionRequiredError determines whether a particular file needs one.
func RegisteredPaletteExtensions() map[string]string {
	result := make(map[string]string)
	for _, d := range registeredDecoders() {
		if texture, ok := d.(interface {
			FormatDescriber
			PaletteExtension() string
		}); ok {
			for _, ext := range texture.FormatInfo().Extensions {
				result[ext] = texture.PaletteExtension()
			}
		}
	}
	return result
}

// ImageInfo describes a registered format. Dimensions are zero for decoders
// without a header reader. MimeType is the first advertised MIME type.
type ImageInfo struct {
	Format, MimeType string
	Width, Height    int
}

// MatchSignature examines at most 128 bytes. It never uses length-only or
// structural heuristics. A match does not imply a valid or complete image.
func MatchSignature(header []byte) (string, bool) {
	data := header[:min(len(header), 128)]
	registered := registeredDecoders()
	if d := signatureDecoder(data, registered); d != nil {
		return d.Format(), true
	}
	for _, d := range registered {
		if m, ok := d.(interface{ MatchHeader([]byte) bool }); ok && m.MatchHeader(data) {
			return d.Format(), true
		}
	}
	return "", false
}

// Identify follows Decode's registry precedence without decoding a raster.
// A recognized but invalid header returns the format along with its error.
func Identify(data []byte) (ImageInfo, error) {
	if len(data) > imagelimit.MaxBytes {
		return ImageInfo{}, ErrInputTooLarge
	}
	d := selectDecoder(data, registeredDecoders())
	if d == nil {
		return ImageInfo{}, image.ErrFormat
	}
	info := ImageInfo{Format: d.Format()}
	if f, ok := d.(FormatDescriber); ok {
		if types := f.FormatInfo().MimeTypes; len(types) > 0 {
			info.MimeType = types[0]
		}
	}
	cfg, err := imageConfig(d, data)
	info.Width, info.Height = cfg.Width, cfg.Height
	return info, err
}

func imageConfig(d Decoder, data []byte) (image.Config, error) {
	if c, ok := d.(interface {
		ImageConfig([]byte) (image.Config, error)
	}); ok {
		return c.ImageConfig(data)
	}
	return image.Config{}, nil
}

// ErrDecodeLimit reports a pixel, dimension or decoded buffer budget violation.
var ErrDecodeLimit = errors.New("image exceeds decode limits")

// DecodeLimits tightens full raster and encoded input limits. Zero retains
// library defaults. MaxDecodedBytes counts decoded raster storage and is
// forwarded to codecs with their own workspace limits.
type DecodeLimits struct {
	MaxInputBytes                                   int64
	MaxPixels, MaxWidth, MaxHeight, MaxDecodedBytes int
}

func (l DecodeLimits) normalized() (DecodeLimits, error) {
	if l.MaxInputBytes < 0 || l.MaxPixels < 0 || l.MaxWidth < 0 || l.MaxHeight < 0 || l.MaxDecodedBytes < 0 {
		return l, fmt.Errorf("%w: negative budget", ErrDecodeLimit)
	}
	if l.MaxInputBytes == 0 || l.MaxInputBytes > imagelimit.MaxBytes {
		l.MaxInputBytes = imagelimit.MaxBytes
	}
	if l.MaxDecodedBytes == 0 || l.MaxDecodedBytes > imagelimit.MaxBytes {
		l.MaxDecodedBytes = imagelimit.MaxBytes
	}
	if l.MaxPixels == 0 || l.MaxPixels > imagelimit.MaxPixels {
		l.MaxPixels = imagelimit.MaxPixels
	}
	return l, nil
}

// CheckBytes checks aggregate or padded raster storage before allocation.
// Call CheckRaster separately for the logical image dimensions.
func (l DecodeLimits) CheckBytes(n int64) error {
	limits, err := l.normalized()
	if err != nil {
		return err
	}
	if n < 0 || n > int64(limits.MaxDecodedBytes) {
		return ErrDecodeLimit
	}
	return nil
}

// CheckRaster checks a prospective allocation without multiplying dimensions.
func (l DecodeLimits) CheckRaster(w, h, bpp int) error {
	l, err := l.normalized()
	if err != nil {
		return err
	}
	if w <= 0 || h <= 0 || bpp <= 0 {
		return errors.New("invalid raster dimensions")
	}
	if (l.MaxWidth > 0 && w > l.MaxWidth) || (l.MaxHeight > 0 && h > l.MaxHeight) || w > l.MaxPixels/h || w > l.MaxDecodedBytes/bpp/h {
		return ErrDecodeLimit
	}
	return nil
}

// RasterBytes checks the logical dimensions and returns the standard storage
// allowance for a Go image. Codecs must add any padding or wider native samples.
func (l DecodeLimits) RasterBytes(cfg image.Config) (int, error) {
	bpp := rasterBytes(cfg.ColorModel)
	if err := l.CheckRaster(cfg.Width, cfg.Height, bpp); err != nil {
		return 0, err
	}
	return cfg.Width * cfg.Height * bpp, nil
}

func rasterBytes(model color.Model) int {
	switch model {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model:
		return 8
	}
	return 4
}

// DecodeWithLimits decodes a complete image, without preview substitutions.
func DecodeWithLimits(data []byte, l DecodeLimits) (*Image, error) {
	return decodeLimited(context.Background(), data, l, nil)
}

// PreviewTransform applies a decoder's display orientation to a fitted raster.
// It preserves the pixel count and may exchange width and height.
type PreviewTransform func(context.Context, image.Image) (*image.NRGBA, error)

// PreviewOptions separates the output box from the full decode budget.
// MaxWidth and MaxHeight default to 1024. Reduce optionally supplies the
// native JPEG/PNG row decoder from adapters/nativepreview.
type PreviewOptions struct {
	// Palette supplies the complete file requested by CompanionRequiredError.
	// The input limit applies to each file separately.
	Palette []byte

	// FullSize skips resizing and native reduction. Camera decoders request
	// the largest stored preview. Decode limits still apply. If the saved
	// composite exceeds the budget, PSD and PSB may return an embedded
	// thumbnail with a warning in [Image.Warnings].
	FullSize bool

	// AutoOrient applies JPEG, MPO, TIFF, PNG and WebP EXIF rotation and mirroring for display.
	// MaxWidth and MaxHeight describe the displayed image.
	AutoOrient bool

	MaxWidth, MaxHeight, MaxPixels, MaxDecodedBytes int
	MaxInputBytes                                   int64
	Reduce                                          func(context.Context, string, []byte, int, int) (*image.NRGBA, error)
}

// Limits returns the budgets for decoding a stored raster before fitting.
func (o PreviewOptions) Limits() DecodeLimits {
	return DecodeLimits{MaxInputBytes: o.MaxInputBytes, MaxPixels: o.MaxPixels, MaxDecodedBytes: o.MaxDecodedBytes}
}

// DecodePreview reads at most the encoded limit plus one byte. The caller
// retains ownership of r. Use DecodePreviewBytes for already buffered data.
func DecodePreview(ctx context.Context, r io.Reader, o PreviewOptions) (*Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.MaxWidth < 0 || o.MaxHeight < 0 {
		return nil, ErrDecodeLimit
	}
	if r == nil {
		return nil, errors.New("nil preview reader")
	}
	l, err := o.Limits().normalized()
	if err != nil {
		return nil, err
	}
	data, err := readPreview(ctx, r, l.MaxInputBytes)
	if err != nil {
		return nil, err
	}
	return DecodePreviewBytes(ctx, data, o)
}

type previewReader struct {
	ctx context.Context
	r   io.Reader
}

func (r previewReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b[:min(len(b), 64<<10)])
}
func readPreview(ctx context.Context, r io.Reader, n int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(previewReader{ctx, r}, n+1))
	if int64(len(data)) > n {
		return nil, ErrInputTooLarge
	}
	return data, err
}

// DecodePreviewBytes returns one still image fitted inside the requested box.
// Source pixels are decoded at full size only when the decode budget permits.
func DecodePreviewBytes(ctx context.Context, data []byte, o PreviewOptions) (*Image, error) {
	if o.MaxWidth < 0 || o.MaxHeight < 0 {
		return nil, ErrDecodeLimit
	}
	if o.FullSize {
		o.MaxWidth, o.MaxHeight = imagelimit.MaxPixels, imagelimit.MaxPixels
		o.Reduce = nil
	}
	if o.MaxWidth == 0 {
		o.MaxWidth = 1024
	}
	if o.MaxHeight == 0 {
		o.MaxHeight = 1024
	}
	return decodeLimited(ctx, data, o.Limits(), &o)
}

func decodeLimited(ctx context.Context, data []byte, l DecodeLimits, o *PreviewOptions) (*Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	limits, err := l.normalized()
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limits.MaxInputBytes {
		return nil, ErrInputTooLarge
	}
	if o != nil && (int64(len(o.Palette)) > limits.MaxInputBytes || len(o.Palette) > imagelimit.MaxBytes-len(data)) {
		return nil, ErrInputTooLarge
	}
	d := selectDecoder(data, registeredDecoders())
	if d == nil {
		return nil, image.ErrFormat
	}
	var transform PreviewTransform
	var swapAxes bool
	var orientation int
	if o != nil && o.AutoOrient {
		if decoder, ok := d.(interface {
			PreviewTransform([]byte) (bool, PreviewTransform)
		}); ok {
			swapAxes, transform = decoder.PreviewTransform(data)
		} else {
			orientation = exiforient.Read(d.Format(), data)
			swapAxes = orientation >= 5
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if swapAxes {
			// Fit and reduce in stored coordinates before rotating the smaller raster.
			o.MaxWidth, o.MaxHeight = o.MaxHeight, o.MaxWidth
		}
	}
	img, err := decodeSelected(ctx, d, data, limits, o)
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, &DecodeError{Format: d.Format(), Err: err}
	}
	if img == nil || img.Image == nil {
		return nil, errors.New("decoder returned no image")
	}
	size := img.Bounds().Size()
	if err := limits.CheckRaster(size.X, size.Y, rasterBytes(img.ColorModel())); err != nil {
		return nil, err
	}
	if o != nil {
		img.Frames = nil
		out := o.fit(size)
		if out != size {
			img.Image = previewscale.Shrink(img.Image, out)
		}
		if transform != nil {
			pixels, err := transform(ctx, img.Image)
			if err != nil {
				return nil, err
			}
			if swapAxes {
				out.X, out.Y = out.Y, out.X
			}
			if pixels == nil || pixels.Bounds().Size() != out {
				return nil, errors.New("invalid display transform dimensions")
			}
			img.Image = pixels
		} else if orientation > 1 {
			img = img.oriented(orientation)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return img, nil
}

func (o PreviewOptions) fit(size image.Point) image.Point {
	w, h := int64(size.X), int64(size.Y)
	if w > int64(o.MaxWidth) || h > int64(o.MaxHeight) {
		if int64(min(o.MaxWidth, imagelimit.MaxPixels))*h < int64(min(o.MaxHeight, imagelimit.MaxPixels))*w {
			h, w = max(1, h*int64(o.MaxWidth)/w), int64(o.MaxWidth)
		} else {
			w, h = max(1, w*int64(o.MaxHeight)/h), int64(o.MaxHeight)
		}
	}
	return image.Pt(int(w), int(h))
}

func decodeSelected(ctx context.Context, d Decoder, data []byte, l DecodeLimits, o *PreviewOptions) (*Image, error) {
	// Some codecs must open the container to obtain dimensions and already
	// check all raster limits before allocation in DecodeLimited. Let them
	// reuse that parse for full decodes. Preview selection, Identify and
	// decoders without this explicit guarantee keep the header pass.
	if o == nil {
		if c, ok := d.(interface {
			ChecksRasterLimits() bool
			DecodeLimited([]byte, DecodeLimits) (*Image, error)
		}); ok && c.ChecksRasterLimits() {
			return c.DecodeLimited(data, l)
		}
	}
	if o != nil {
		if s, ok := d.(interface {
			PreviewSource(context.Context, []byte, PreviewOptions) (*Image, error)
		}); ok {
			return s.PreviewSource(ctx, data, *o)
		}
		if c, ok := d.(interface {
			PreviewCanvas([]byte) (*zip.File, image.Point, error)
		}); ok {
			file, size, err := c.PreviewCanvas(data)
			if err != nil {
				return nil, err
			}
			if file != nil {
				return decodeCanvas(ctx, file, size, d.Format(), l, *o)
			}
		}
	}
	cfg, err := imageConfig(d, data)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if cfg.Width != 0 || cfg.Height != 0 {
		reduced, err := prepareRaster(ctx, d.Format(), data, cfg, l, o)
		if err != nil || reduced != nil {
			return reduced, err
		}
	}
	if o != nil {
		if o.Palette != nil {
			paired, ok := d.(interface {
				DecodeWithPalette([]byte, []byte) (*Image, error)
			})
			if !ok {
				return nil, fmt.Errorf("%s does not accept a companion palette", d.Format())
			}
			return paired.DecodeWithPalette(data, o.Palette)
		}
		if p, ok := d.(interface {
			Preview(context.Context, []byte, PreviewOptions) (*Image, error)
		}); ok {
			return p.Preview(ctx, data, *o)
		}
	}
	if c, ok := d.(interface {
		DecodeLimited([]byte, DecodeLimits) (*Image, error)
	}); ok {
		return c.DecodeLimited(data, l)
	}
	return d.Decode(data)
}

func decodeCanvas(ctx context.Context, file *zip.File, size image.Point, format string, l DecodeLimits, o PreviewOptions) (img *Image, err error) {
	if file.UncompressedSize64 > uint64(l.MaxInputBytes) {
		return nil, ErrInputTooLarge
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	// Read through EOF for ZIP integrity validation, including trailing bytes.
	b, err := readPreview(ctx, r, int64(file.UncompressedSize64))
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if size != (image.Point{}) && size != image.Pt(cfg.Width, cfg.Height) {
		return nil, errors.New("saved canvas dimensions disagree with manifest")
	}
	// Do not dispatch embedded data through the format registry. A
	// document decoder also works when registered without formats/png.
	reduced, err := prepareRaster(ctx, "png", b, cfg, l, &o)
	if err != nil {
		return nil, err
	}
	if reduced != nil {
		reduced.Format = format
		return reduced, nil
	}
	pixels, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return &Image{Image: pixels, Format: format}, nil
}

// prepareRaster returns nil, nil only when a full raster fits the budget.
// Native reducers can bypass the full-raster cost, never the output limits.
func prepareRaster(ctx context.Context, format string, data []byte, cfg image.Config, l DecodeLimits, o *PreviewOptions) (*Image, error) {
	size := image.Pt(cfg.Width, cfg.Height)
	if size.X <= 0 || size.Y <= 0 {
		return nil, image.ErrFormat
	}
	_, err := l.RasterBytes(cfg)
	if o == nil || o.Reduce == nil || (format != "jpeg" && format != "png") {
		return nil, err
	}
	out := o.fit(size)
	if out == size {
		return nil, err
	}
	if err := l.CheckRaster(out.X, out.Y, 4); err != nil {
		return nil, err
	}
	pixels, err := o.Reduce(ctx, format, data, max(out.X, out.Y), l.MaxDecodedBytes)
	if err != nil {
		return nil, err
	}
	if pixels == nil {
		return nil, errors.New("preview reducer returned no pixels")
	}
	return &Image{Image: pixels, Format: format}, nil
}
