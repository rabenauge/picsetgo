//go:build libheif && cgo

package heif

/*
#cgo pkg-config: libheif
#include <stdlib.h>
#include <libheif/heif.h>

#if !LIBHEIF_HAVE_VERSION(1, 16, 0)
#error picsetgo requires libheif >= 1.16
#endif

enum { picsetgo_has_memory_limit = LIBHEIF_HAVE_VERSION(1, 20, 0) };

static int picsetgo_set_limits(struct heif_context* ctx, uint64_t pixels,
                               uint64_t bytes, int maximum_dimension, int require_memory_limit) {
#if LIBHEIF_HAVE_VERSION(1, 20, 0)
    struct heif_security_limits* limits = heif_context_get_security_limits(ctx);
    if (!limits->max_image_size_pixels || limits->max_image_size_pixels > pixels)
        limits->max_image_size_pixels = pixels;
    if (!limits->max_memory_block_size || limits->max_memory_block_size > bytes)
        limits->max_memory_block_size = bytes;
    if (!limits->max_total_memory || limits->max_total_memory > bytes)
        limits->max_total_memory = bytes;
#else
    if (require_memory_limit) return 0;
    heif_context_set_maximum_image_size_limit(ctx, maximum_dimension);
#endif
    return 1;
}

static const uint8_t* picsetgo_get_plane(const struct heif_image* image,
                                        size_t* stride) {
#if LIBHEIF_HAVE_VERSION(1, 20, 0)
    return heif_image_get_plane_readonly2(image, heif_channel_interleaved, stride);
#else
    int old_stride = 0;
    const uint8_t* plane = heif_image_get_plane_readonly(image, heif_channel_interleaved, &old_stride);
    *stride = old_stride > 0 ? (size_t)old_stride : 0;
    return plane;
#endif
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"
	"unsafe"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Enabled reports whether the native HEIC decoder was built in.
const Enabled = true

// NativeMemoryLimit reports support for the libheif context allocation limit.
const NativeMemoryLimit = C.picsetgo_has_memory_limit != 0

// Serialize reference-count changes and plugin loading/unloading. Each active
// decode holds a libheif reference until all of its native objects are freed.
var lifecycle sync.Mutex

func acquireLibrary() error {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	return nativeError("initialize", C.heif_init(nil))
}

func releaseLibrary() {
	lifecycle.Lock()
	defer lifecycle.Unlock()
	C.heif_deinit()
}

func nativeError(operation string, err C.struct_heif_error) error {
	if err.code == C.heif_error_Ok {
		return nil
	}
	cause := fmt.Errorf("libheif %s: %s (code %d/%d)", operation, C.GoString(err.message), int(err.code), int(err.subcode))
	if err.subcode == C.heif_suberror_Security_limit_exceeded {
		return errors.Join(picsetgo.ErrDecodeLimit, cause)
	}
	return cause
}

// Decode converts the primary image to eight-bit RGB with straight alpha.
func Decode(data []byte, format string) (*picsetgo.Image, error) {
	return DecodeWithLimits(data, format, DecodeOptions{})
}

// DecodeConfig parses the primary image dimensions without decoding its raster.
func DecodeConfig(data []byte, format string, limits DecodeOptions) (image.Config, error) {
	input, err := openInput(data, format, limits)
	if err != nil {
		return image.Config{}, err
	}
	defer input.close()
	return image.Config{ColorModel: color.NRGBAModel, Width: input.width, Height: input.height}, nil
}

type nativeInput struct {
	data          unsafe.Pointer
	ctx           *C.struct_heif_context
	handle        *C.struct_heif_image_handle
	width, height int
	limits        DecodeOptions
}

func (input *nativeInput) close() {
	if input.handle != nil {
		C.heif_image_handle_release(input.handle)
	}
	if input.ctx != nil {
		C.heif_context_free(input.ctx)
	}
	if input.data != nil {
		C.free(input.data)
	}
	releaseLibrary()
}

func openInput(data []byte, format string, requested DecodeOptions) (*nativeInput, error) {
	if len(data) == 0 || Detect(data) != format {
		return nil, errors.New("invalid HEIC/AVIF signature")
	}
	limits, err := requested.normalized()
	if err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(len(data)); err != nil {
		return nil, err
	}
	if err := acquireLibrary(); err != nil {
		return nil, err
	}
	input := &nativeInput{limits: limits}
	success := false
	defer func() {
		if !success {
			input.close()
		}
	}()
	// C owns this immutable snapshot until the last native object is released.
	input.data = C.CBytes(data)
	input.ctx = C.heif_context_alloc()
	if input.ctx == nil {
		return nil, errors.New("libheif could not allocate a context")
	}
	requireMemory := C.int(0)
	if requested.MaxMemoryBytes > 0 {
		requireMemory = 1
	}
	if C.picsetgo_set_limits(input.ctx, C.uint64_t(limits.MaxPixels), C.uint64_t(limits.MaxMemoryBytes), C.int(math.Sqrt(float64(limits.MaxPixels))), requireMemory) == 0 {
		return nil, errors.New("caller native-memory limits require libheif >= 1.20")
	}
	if err := nativeError("read", C.heif_context_read_from_memory_without_copy(input.ctx, input.data, C.size_t(len(data)), nil)); err != nil {
		return nil, err
	}
	if err := nativeError("primary image", C.heif_context_get_primary_image_handle(input.ctx, &input.handle)); err != nil {
		return nil, err
	}
	// A crop can hide a large coded image. The visible handle dimensions alone
	// do not prove that its underlying codec allocation meets the caller's cap.
	codedWidth := int(C.heif_image_handle_get_ispe_width(input.handle))
	codedHeight := int(C.heif_image_handle_get_ispe_height(input.handle))
	codedPixels, err := imagelimit.PixelCount(codedWidth, codedHeight)
	if err != nil {
		return nil, err
	}
	if codedPixels > limits.MaxPixels {
		return nil, fmt.Errorf("coded image exceeds caller pixel limit: %w", picsetgo.ErrDecodeLimit)
	}
	input.width = int(C.heif_image_handle_get_width(input.handle))
	input.height = int(C.heif_image_handle_get_height(input.handle))
	if err := limits.dimensions(input.width, input.height); err != nil {
		return nil, err
	}
	success = true
	return input, nil
}

// DecodeWithLimits tightens allocation limits before reading or decoding.
func DecodeWithLimits(data []byte, format string, limits DecodeOptions) (*picsetgo.Image, error) {
	input, errGo := openInput(data, format, limits)
	if errGo != nil {
		return nil, errGo
	}
	defer input.close()
	handle := input.handle
	width, height := input.width, input.height
	if err := input.limits.rasterBytes(width, height); err != nil {
		return nil, err
	}

	options := C.heif_decoding_options_alloc()
	if options == nil {
		return nil, errors.New("libheif could not allocate decoding options")
	}
	defer C.heif_decoding_options_free(options)
	options.convert_hdr_to_8bit = 1
	options.strict_decoding = 1
	var decoded *C.struct_heif_image
	err := C.heif_decode_image(handle, &decoded, C.heif_colorspace_RGB, C.heif_chroma_interleaved_RGBA, options)
	// A plugin may have allocated an image even when it reports an error.
	if decoded != nil {
		defer C.heif_image_release(decoded)
	}
	if err := nativeError("decode (check HEVC/AV1 decoder plugins)", err); err != nil {
		return nil, err
	}
	if decoded == nil {
		return nil, errors.New("libheif returned no decoded image")
	}

	// The decoded plane can differ from the signalled handle dimensions due
	// to transforms or inconsistent input. Always copy using the plane size.
	width = int(C.heif_image_get_width(decoded, C.heif_channel_interleaved))
	height = int(C.heif_image_get_height(decoded, C.heif_channel_interleaved))
	if err := input.limits.rasterBytes(width, height); err != nil {
		return nil, err
	}
	var stride C.size_t
	plane := C.picsetgo_get_plane(decoded, &stride)
	rowBytes, errGo := imagelimit.Bytes(width, 4)
	if errGo != nil {
		return nil, errGo
	}
	if uint64(stride) > uint64(input.limits.MaxMemoryBytes) {
		return nil, fmt.Errorf("libheif stride exceeds caller memory limit: %w", picsetgo.ErrDecodeLimit)
	}
	if plane == nil || int(stride) < rowBytes || C.heif_image_get_bits_per_pixel_range(decoded, C.heif_channel_interleaved) != 8 {
		return nil, errors.New("libheif returned an invalid RGBA plane")
	}
	// Only the visible part of the last row is accessed, not its padding.
	rowOffset, errGo := imagelimit.Bytes(height-1, int(stride))
	if errGo != nil {
		return nil, errGo
	}
	planeBytes, errGo := imagelimit.Add(rowOffset, rowBytes)
	if errGo != nil {
		return nil, errGo
	}
	if planeBytes > input.limits.MaxMemoryBytes {
		return nil, fmt.Errorf("libheif plane exceeds caller memory limit: %w", picsetgo.ErrDecodeLimit)
	}
	pixels := unsafe.Slice((*byte)(unsafe.Pointer(plane)), planeBytes)
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+rowBytes], pixels[y*int(stride):y*int(stride)+rowBytes])
	}
	if C.heif_image_is_premultiplied_alpha(decoded) != 0 {
		for i := 0; i < len(out.Pix); i += 4 {
			p := out.Pix[i:][:4]
			switch a := uint32(p[3]); a {
			case 255:
				continue
			case 0:
				clear(p[:3])
			default:
				// Match color.NRGBAModel: unassociate at 16 bits before taking the high byte.
				for c := range 3 {
					p[c] = byte((uint32(p[c]) * 65535 / a) >> 8)
				}
			}
		}
	}
	result := &picsetgo.Image{
		Image:  out,
		Format: format,
		Meta:   map[string]any{"width": width, "height": height},
	}
	if C.heif_image_handle_get_luma_bits_per_pixel(handle) > 8 {
		result.Warnings = append(result.Warnings, "High-bit-depth image converted to 8-bit RGB; HDR rendering is not preserved.")
	}
	return result, nil
}
