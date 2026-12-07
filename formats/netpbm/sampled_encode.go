package netpbm

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"math"
	"strconv"
	"unicode/utf16"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// EncodeSamplesContext streams a validated sampled image to w. It owns neither
// the writer nor the source and never mutates sample arrays. Validation precedes
// the first byte. Writer failure/cancellation can leave partial output; callers
// needing an atomic file should write a temporary file and replace on success.
func EncodeSamplesContext(ctx context.Context, w io.Writer, source *SampledImage, options SampleEncodeOptions) error {
	if ctx == nil {
		return sampleValidation("nil context")
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if nativeexport.NilWriter(w) {
		return sampleValidation("nil writer")
	}
	p, e := prepareSampleEncoding(ctx, source, options)
	if e != nil {
		return e
	}
	out := bufio.NewWriterSize(sampleContextWriter{ctx: ctx, w: w}, 32<<10)
	if _, e = out.WriteString(p.magic + "\n"); e != nil {
		return e
	}
	if p.comments {
		for _, c := range source.Comments {
			if e = out.WriteByte('#'); e != nil {
				return e
			}
			for _, r := range c {
				if r <= 0xffff {
					e = out.WriteByte(byte(r))
				} else {
					a, b := utf16.EncodeRune(r)
					e = out.WriteByte(byte(a))
					if e == nil {
						e = out.WriteByte(byte(b))
					}
				}
				if e != nil {
					return e
				}
			}
			if e = out.WriteByte('\n'); e != nil {
				return e
			}
		}
	}
	if _, e = out.WriteString(p.tail); e != nil {
		return e
	}
	h := source.Header
	if h.SampleType == "float32" {
		var word [4]byte
		rowSamples := h.Width * h.Channels
		for row := 0; row < h.Height; row++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			srcRow := row
			if p.rowOrder == "bottom-up" {
				srcRow = h.Height - 1 - row
			}
			for i := 0; i < rowSamples; i++ {
				if i&4095 == 0 {
					if e = ctx.Err(); e != nil {
						return e
					}
				}
				bits := math.Float32bits(source.Floats[srcRow*rowSamples+i])
				if p.byteOrder == "little-endian" {
					binary.LittleEndian.PutUint32(word[:], bits)
				} else {
					binary.BigEndian.PutUint32(word[:], bits)
				}
				if _, e = out.Write(word[:]); e != nil {
					return e
				}
			}
		}
	} else if p.magic == "P4" {
		for y := 0; y < h.Height; y++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			for x := 0; x < h.Width; x += 8 {
				var packed byte
				for bit := 0; bit < 8 && x+bit < h.Width; bit++ {
					if source.Unsigned[y*h.Width+x+bit] != 0 {
						packed |= 0x80 >> bit
					}
				}
				if e = out.WriteByte(packed); e != nil {
					return e
				}
			}
		}
	} else if p.mode == "plain" {
		line := 0
		var token [8]byte
		for i, s := range source.Unsigned {
			if i&4095 == 0 {
				if e = ctx.Err(); e != nil {
					return e
				}
			}
			value := strconv.AppendUint(token[:0], uint64(s), 10)
			if line > 0 {
				separator := byte(' ')
				if line+1+len(value) > 70 {
					separator = '\n'
					line = 0
				} else {
					line++
				}
				if e = out.WriteByte(separator); e != nil {
					return e
				}
			}
			if _, e = out.Write(value); e != nil {
				return e
			}
			line += len(value)
			if (i+1)%(h.Width*h.Channels) == 0 {
				if e = out.WriteByte('\n'); e != nil {
					return e
				}
				line = 0
			}
		}
	} else {
		var word [2]byte
		for i, s := range source.Unsigned {
			if i&4095 == 0 {
				if e = ctx.Err(); e != nil {
					return e
				}
			}
			if p.maxval < 256 {
				e = out.WriteByte(byte(s))
			} else {
				binary.BigEndian.PutUint16(word[:], s)
				_, e = out.Write(word[:])
			}
			if e != nil {
				return e
			}
		}
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return out.Flush()
}

type sampleContextWriter struct {
	ctx context.Context
	w   io.Writer
}

func (w sampleContextWriter) Write(p []byte) (int, error) {
	if e := w.ctx.Err(); e != nil {
		return 0, e
	}
	return w.w.Write(p)
}

// SampleEncodedSizeContext validates the same source/options as encoding and
// returns its exact byte count without allocating a raster or writing output.
// This lets preview callers reject oversized/invalid exports before file choice.
func SampleEncodedSizeContext(ctx context.Context, source *SampledImage, options SampleEncodeOptions) (int64, error) {
	if ctx == nil {
		return 0, sampleValidation("nil context")
	}
	if e := ctx.Err(); e != nil {
		return 0, e
	}
	plan, e := prepareSampleEncoding(ctx, source, options)
	if e != nil {
		return 0, e
	}
	return plan.size, nil
}
