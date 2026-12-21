//go:build cgo

// Package jpegpreview decodes large JPEG images at thumbnail resolution.
package jpegpreview

/*
#cgo pkg-config: libjpeg
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
#include <setjmp.h>
#include <jpeglib.h>

typedef struct {
	struct jpeg_decompress_struct jpeg;
	struct jpeg_error_mgr errors;
	jmp_buf failure;
	char message[JMSG_LENGTH_MAX];
	JSAMPARRAY row;
	int width, height, next;
 uint64_t coefficients;
	boolean seen[MAX_COMPONENTS];
} mm_jpeg;

static void mm_jpeg_error(j_common_ptr jpeg) {
	mm_jpeg *d = (mm_jpeg *)jpeg;
	(*jpeg->err->format_message)(jpeg, d->message);
	longjmp(d->failure, 1);
}

// Treat warnings such as a synthesized EOI after truncated input as errors.
static void mm_jpeg_message(j_common_ptr jpeg, int level) {
	if (level < 0) mm_jpeg_error(jpeg);
}

static int mm_jpeg_header(mm_jpeg *d, const unsigned char *input, size_t size, int target) {
	d->jpeg.err = jpeg_std_error(&d->errors);
	d->errors.error_exit = mm_jpeg_error;
	d->errors.emit_message = mm_jpeg_message;
	if (setjmp(d->failure)) return 0;
	jpeg_create_decompress(&d->jpeg);
	jpeg_mem_src(&d->jpeg, input, size);
	jpeg_read_header(&d->jpeg, TRUE);
	unsigned w = d->jpeg.image_width, h = d->jpeg.image_height;
	if ((uint64_t)w*h > 1000000000) {
		snprintf(d->message, sizeof(d->message), "JPEG exceeds the preview pixel budget");
		return 0;
	}
	if (jpeg_has_multiple_scans(&d->jpeg)) {
		// libjpeg stores a full DCT block for every component block, padded to
		// whole MCUs. Output downscaling does not reduce these arrays.
		uint64_t bytes = 0;
		for (int i = 0; i < d->jpeg.num_components; ++i) {
			jpeg_component_info *c = &d->jpeg.comp_info[i];
			unsigned hsample = c->h_samp_factor, vsample = c->v_samp_factor;
			uint64_t columns = (c->width_in_blocks + hsample-1) / hsample * hsample;
			uint64_t rows = (c->height_in_blocks + vsample-1) / vsample * vsample;
			bytes += columns * rows * sizeof(JBLOCK);
		}
		if (bytes > (320ULL << 20)) {
			snprintf(d->message, sizeof(d->message), "multi-scan JPEG exceeds the 320 MiB coefficient budget");
			return 0;
		}
		d->coefficients = bytes;
  d->jpeg.buffered_image = TRUE;
	}
	unsigned edge = w > h ? w : h;
	unsigned out = edge < (unsigned)target ? edge : (unsigned)target;
	d->width = (uint64_t)w*out/edge;
	d->height = (uint64_t)h*out/edge;
	if (!d->width) d->width = 1;
	if (!d->height) d->height = 1;
	// Downsample DCT blocks before scanline conversion. Keep enough samples
	// for the requested size, then sample the centers of the output pixels.
	unsigned denom = 1;
	while (denom < 8 && edge >= 2*denom*out) denom *= 2;
	d->jpeg.scale_num = 1;
	d->jpeg.scale_denom = denom;
	d->jpeg.out_color_space = JCS_RGB;
	return 1;
}

static int mm_jpeg_start(mm_jpeg *d) {
	if (setjmp(d->failure)) return 0;
	jpeg_start_decompress(&d->jpeg);
	d->row = (*d->jpeg.mem->alloc_sarray)((j_common_ptr)&d->jpeg, JPOOL_IMAGE, d->jpeg.output_width*3, 1);
	return 1;
}

// Consume progressive and sequential scans in small batches so a cancelled or superseded
// request can release its coefficient buffer before the next preview starts.
static int mm_jpeg_scans(mm_jpeg *d) {
	if (setjmp(d->failure)) return -1;
	for (int i = 0; i < 8; ++i) {
		int status = jpeg_consume_input(&d->jpeg);
		if (d->jpeg.input_scan_number > 64) {
			snprintf(d->message, sizeof(d->message), "multi-scan JPEG exceeds the 64-scan preview limit");
			return -1;
		}
		// In sequential mode each component must be transmitted exactly
		// once. Buffered output could otherwise show incomplete colors.
		if (!d->jpeg.progressive_mode && status == JPEG_SCAN_COMPLETED) {
			for (int j = 0; j < d->jpeg.comps_in_scan; ++j) {
				int index = d->jpeg.cur_comp_info[j]->component_index;
				if (d->seen[index]) {
					snprintf(d->message, sizeof(d->message), "repeated sequential JPEG component");
					return -1;
				}
				d->seen[index] = TRUE;
			}
		}
		if (status == JPEG_REACHED_EOI) {
			if (!d->jpeg.progressive_mode) {
				for (int j = 0; j < d->jpeg.num_components; ++j) {
					if (!d->seen[j]) {
						snprintf(d->message, sizeof(d->message), "missing sequential JPEG component");
						return -1;
					}
				}
			}
			jpeg_start_output(&d->jpeg, d->jpeg.input_scan_number);
			return 1;
		}
	}
	return 0;
}

static int mm_jpeg_rows(mm_jpeg *d, unsigned char *output) {
	if (setjmp(d->failure)) return -1;
	unsigned w = d->jpeg.output_width, h = d->jpeg.output_height;
	for (int i = 0; i < 32 && d->jpeg.output_scanline < h; ++i) {
		unsigned y = d->jpeg.output_scanline;
		jpeg_read_scanlines(&d->jpeg, d->row, 1);
		if (d->next >= d->height || y != (2u*d->next+1)*h/(2u*d->height)) continue;
		unsigned char *dest = output + (size_t)d->next*d->width*4;
		for (int x = 0; x < d->width; ++x) {
			unsigned sx = (2u*x+1)*w/(2u*d->width);
			for (int c = 0; c < 3; ++c) dest[4*x+c] = d->row[0][3*sx+c];
			dest[4*x+3] = 255;
		}
		++d->next;
	}
	if (d->jpeg.output_scanline < h) return 0;
	if (d->jpeg.buffered_image) jpeg_finish_output(&d->jpeg);
	jpeg_finish_decompress(&d->jpeg);
	return 1;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"github.com/rabenauge/picsetgo"
	"image"
	"runtime"
	"unsafe"
)

const Available = true

var coefficientSlot = make(chan struct{}, 1)

func Decode(ctx context.Context, data []byte, target int) (*image.NRGBA, error) {
	return DecodeLimited(ctx, data, target, 512<<20)
}

func DecodeLimited(ctx context.Context, data []byte, target, budget int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > 64<<20 {
		return nil, errors.New("JPEG exceeds preview byte budget")
	}
	d := (*C.mm_jpeg)(C.calloc(1, C.sizeof_mm_jpeg))
	if d == nil {
		return nil, errors.New("JPEG decoder allocation failed")
	}
	defer C.free(unsafe.Pointer(d))
	var pin runtime.Pinner
	pin.Pin(&data[0])
	defer pin.Unpin()
	holdsSlot := false
	defer func() {
		C.jpeg_destroy_decompress(&d.jpeg)
		if holdsSlot {
			<-coefficientSlot
		}
	}()
	if C.mm_jpeg_header(d, (*C.uchar)(unsafe.Pointer(&data[0])), C.size_t(len(data)), C.int(min(max(1, target), 1024))) == 0 {
		return nil, fmt.Errorf("JPEG preview: %s", C.GoString(&d.message[0]))
	}
	if budget <= 0 || uint64(d.coefficients)+uint64(d.width)*uint64(d.height)*4 > uint64(budget) {
		return nil, picsetgo.ErrDecodeLimit
	}
	if d.jpeg.buffered_image != 0 {
		select {
		case coefficientSlot <- struct{}{}:
			holdsSlot = true
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if C.mm_jpeg_start(d) == 0 {
		return nil, fmt.Errorf("JPEG preview: %s", C.GoString(&d.message[0]))
	}
	if holdsSlot {
		for {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			status := C.mm_jpeg_scans(d)
			if status < 0 {
				return nil, fmt.Errorf("JPEG preview: %s", C.GoString(&d.message[0]))
			}
			if status == 1 {
				break
			}
		}
	}
	result := image.NewNRGBA(image.Rect(0, 0, int(d.width), int(d.height)))
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch C.mm_jpeg_rows(d, (*C.uchar)(unsafe.Pointer(&result.Pix[0]))) {
		case -1:
			return nil, fmt.Errorf("JPEG preview: %s", C.GoString(&d.message[0]))
		case 1:
			return result, nil
		}
	}
}
