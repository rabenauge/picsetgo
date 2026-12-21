//go:build cgo

// Package pngpreview decodes a PNG into a bounded, alpha-correct area preview.
// libpng owns format parsing and filtering; no full source bitmap is retained.
package pngpreview

/*
#cgo pkg-config: libpng
#include <png.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <stddef.h>

typedef struct {
    png_structp png;
    png_infop info;
    const unsigned char *input;
    size_t length, offset, allocated;
    unsigned char *row;
    uint64_t *sums;
    png_uint_32 width, height, y;
    int out_width, out_height, pass, passes;
    char error[256];
    size_t budget;
    int over_budget;
} mm_png;

// Aligned allocation headers track libpng's complete live allocation budget.
typedef union { max_align_t align; size_t size; } mm_png_allocation;

static png_voidp mm_png_malloc(png_structp png, png_alloc_size_t size) {
    mm_png *d = (mm_png *)png_get_mem_ptr(png);
    if (size > d->budget - d->allocated || size > 16u*1024u*1024u - d->allocated) { d->over_budget=1; return NULL; }
    mm_png_allocation *p = malloc(sizeof(*p) + size);
    if (!p) return NULL;
    p->size = size;
    d->allocated += size;
    return p + 1;
}

static void mm_png_free(png_structp png, png_voidp pointer) {
    if (!pointer) return;
    mm_png *d = (mm_png *)png_get_mem_ptr(png);
    mm_png_allocation *p = (mm_png_allocation *)pointer - 1;
    d->allocated -= p->size;
    free(p);
}

static void mm_png_error(png_structp png, png_const_charp message) {
    mm_png *d = (mm_png *)png_get_error_ptr(png);
    snprintf(d->error, sizeof(d->error), "%s", message);
    png_longjmp(png, 1);
}

static void mm_png_warning(png_structp png, png_const_charp message) {
    // Non-fatal ancillary metadata warnings do not invalidate image pixels.
    (void)png; (void)message;
}

static void mm_png_read(png_structp png, png_bytep data, png_size_t length) {
    mm_png *d = (mm_png *)png_get_io_ptr(png);
    if (length > d->length - d->offset) png_error(png, "truncated PNG");
    memcpy(data, d->input + d->offset, length);
    d->offset += length;
}

static void mm_png_delete(mm_png *d) {
    if (!d) return;
    if (d->png) png_destroy_read_struct(&d->png, d->info ? &d->info : NULL, NULL);
    free(d->row);
    free(d->sums);
    free(d);
}

static mm_png *mm_png_new(const unsigned char *input, size_t length, int target, size_t budget) {
    mm_png *d = calloc(1, sizeof(*d));
    if (!d) return NULL;
    d->budget = budget;
    d->input = input;
    d->length = length;
    d->png = png_create_read_struct_2(PNG_LIBPNG_VER_STRING, d, mm_png_error,
                                    mm_png_warning, d, mm_png_malloc, mm_png_free);
    if (!d->png) { snprintf(d->error, sizeof(d->error), "libpng allocation failed"); return d; }
    if (setjmp(png_jmpbuf(d->png))) return d;
    d->info = png_create_info_struct(d->png);
    if (!d->info) png_error(d->png, "libpng info allocation failed");
    png_set_read_fn(d->png, d, mm_png_read);
    png_set_user_limits(d->png, 1000000, 1000000);
    png_set_chunk_malloc_max(d->png, 1024*1024);
    png_set_chunk_cache_max(d->png, 16);
    png_set_keep_unknown_chunks(d->png, PNG_HANDLE_CHUNK_NEVER, NULL, 0);
    png_set_crc_action(d->png, PNG_CRC_ERROR_QUIT, PNG_CRC_ERROR_QUIT);
    png_read_info(d->png, d->info);
    d->width = png_get_image_width(d->png, d->info);
    d->height = png_get_image_height(d->png, d->info);
    if (!d->width || !d->height || (uint64_t)d->width*d->height > 1000000000ULL)
        png_error(d->png, "PNG source exceeds preview pixel budget");
    int depth = png_get_bit_depth(d->png, d->info);
    int color = png_get_color_type(d->png, d->info);
    int transparency = png_get_valid(d->png, d->info, PNG_INFO_tRNS);
    if (depth == 16) png_set_strip_16(d->png);
    if (color == PNG_COLOR_TYPE_PALETTE) png_set_palette_to_rgb(d->png);
    if (color == PNG_COLOR_TYPE_GRAY && depth < 8) png_set_expand_gray_1_2_4_to_8(d->png);
    if (transparency) png_set_tRNS_to_alpha(d->png);
    if (color == PNG_COLOR_TYPE_GRAY || color == PNG_COLOR_TYPE_GRAY_ALPHA) png_set_gray_to_rgb(d->png);
    if (!(color & PNG_COLOR_MASK_ALPHA) && !transparency) png_set_filler(d->png, 255, PNG_FILLER_AFTER);
    d->passes = png_set_interlace_handling(d->png);
    png_read_update_info(d->png, d->info);
    if (png_get_channels(d->png, d->info) != 4 || png_get_bit_depth(d->png, d->info) != 8)
        png_error(d->png, "unsupported PNG row format");
    png_size_t row_size = png_get_rowbytes(d->png, d->info);
    if (row_size != (png_size_t)d->width*4) png_error(d->png, "invalid PNG row size");
    png_uint_32 edge = d->width > d->height ? d->width : d->height;
    if (edge > (unsigned)target) {
        d->out_width = (uint64_t)d->width*target/edge;
        d->out_height = (uint64_t)d->height*target/edge;
    } else { d->out_width = d->width; d->out_height = d->height; }
    if (d->out_width < 1) d->out_width = 1;
    if (d->out_height < 1) d->out_height = 1;
    size_t work = row_size + (size_t)d->out_width*d->out_height*36;
    if (work > d->budget - d->allocated) {
        d->over_budget = 1;
        png_error(d->png, "PNG exceeds decoded byte budget");
    }
    d->budget -= work;
    d->row = malloc(row_size);
    d->sums = calloc((size_t)d->out_width*d->out_height*4, sizeof(uint64_t));
    if (!d->row || !d->sums) png_error(d->png, "preview allocation failed");
    return d;
}

// Adam7 passes contain disjoint actual source pixels. libpng expands rows for
// display too; only the actual pass positions may enter the area averages.
static int mm_png_step(mm_png *d) {
    static const unsigned xs[7] = {0,4,0,2,0,1,0}, ys[7] = {0,0,4,0,2,0,1};
    static const unsigned xd[7] = {8,8,4,4,2,2,1}, yd[7] = {8,8,8,4,4,2,2};
    if (setjmp(png_jmpbuf(d->png))) return -1;
    for (int batch = 0; batch < 32 && d->pass < d->passes; batch++) {
        png_read_row(d->png, d->row, NULL);
        unsigned xstart = d->passes == 1 ? 0 : xs[d->pass];
        unsigned xstep = d->passes == 1 ? 1 : xd[d->pass];
        unsigned ystart = d->passes == 1 ? 0 : ys[d->pass];
        unsigned ystep = d->passes == 1 ? 1 : yd[d->pass];
        if (d->y >= ystart && (d->y - ystart)%ystep == 0) {
            size_t oy = (uint64_t)d->y*d->out_height/d->height;
            for (unsigned x = xstart; x < d->width; x += xstep) {
                size_t ox = (uint64_t)x*d->out_width/d->width;
                uint64_t *s = d->sums + (oy*d->out_width + ox)*4;
                const unsigned char *p = d->row + (size_t)x*4;
                s[0] += (unsigned)p[0]*p[3];
                s[1] += (unsigned)p[1]*p[3];
                s[2] += (unsigned)p[2]*p[3];
                s[3] += p[3];
            }
        }
        if (++d->y == d->height) { d->y = 0; d->pass++; }
    }
    if (d->pass < d->passes) return 0;
    png_read_end(d->png, d->info);
    return 1;
}

static void mm_png_pixels(mm_png *d, unsigned char *out) {
    for (int y = 0; y < d->out_height; y++) {
        uint64_t y0 = ((uint64_t)y*d->height + d->out_height-1)/d->out_height;
        uint64_t y1 = ((uint64_t)(y+1)*d->height + d->out_height-1)/d->out_height;
        for (int x = 0; x < d->out_width; x++, out += 4) {
            uint64_t x0 = ((uint64_t)x*d->width + d->out_width-1)/d->out_width;
            uint64_t x1 = ((uint64_t)(x+1)*d->width + d->out_width-1)/d->out_width;
            uint64_t count = (x1-x0)*(y1-y0);
            uint64_t *s = d->sums + ((size_t)y*d->out_width+x)*4;
            out[0] = s[3] ? (s[0]+s[3]/2)/s[3] : 0;
            out[1] = s[3] ? (s[1]+s[3]/2)/s[3] : 0;
            out[2] = s[3] ? (s[2]+s[3]/2)/s[3] : 0;
            out[3] = (s[3]+count/2)/count;
        }
    }
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"github.com/rabenauge/picsetgo"
	"image"
	"unsafe"
)

const Available = true

// Decode retains at most one source row plus a 1024² area accumulator. Input
// stays in native memory until all batches finish, with no retained Go pointer.
func Decode(ctx context.Context, data []byte, target int) (*image.NRGBA, error) {
	return DecodeLimited(ctx, data, target, 512<<20)
}

func DecodeLimited(ctx context.Context, data []byte, target, budget int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > 64<<20 {
		return nil, errors.New("PNG preview input exceeds byte budget")
	}
	if target <= 0 {
		target = 1024
	}
	target = min(target, 1024)
	if budget <= 0 {
		return nil, picsetgo.ErrDecodeLimit
	}
	input := C.CBytes(data)
	if input == nil {
		return nil, errors.New("PNG preview input allocation failed")
	}
	defer C.free(input)
	d := C.mm_png_new((*C.uchar)(input), C.size_t(len(data)), C.int(target), C.size_t(budget))
	if d == nil {
		return nil, errors.New("PNG preview decoder allocation failed")
	}
	defer C.mm_png_delete(d)
	if d.over_budget != 0 {
		return nil, picsetgo.ErrDecodeLimit
	}
	if d.error[0] != 0 {
		return nil, fmt.Errorf("PNG preview: %s", C.GoString(&d.error[0]))
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		status := C.mm_png_step(d)
		if status < 0 {
			if d.over_budget != 0 {
				return nil, picsetgo.ErrDecodeLimit
			}
			return nil, fmt.Errorf("PNG preview: %s", C.GoString(&d.error[0]))
		}
		if status > 0 {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := image.NewNRGBA(image.Rect(0, 0, int(d.out_width), int(d.out_height)))
	C.mm_png_pixels(d, (*C.uchar)(unsafe.Pointer(&result.Pix[0])))
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
