package vp8l

import (
	"context"
	"image"

	"github.com/rabenauge/picsetgo/internal/previewscale"
)

// A VP8L match may refer to already decoded transformed pixels. Bound
// the history by the largest distance the file's Huffman tables can
// encode, including the two-dimensional offsets in the first 120 codes.
func historyPixels(groups []hGroup, width int) int {
	var symbol uint32
	for i := range groups {
		for _, node := range groups[i][huffDistance].nodes {
			if node.children == leafNode {
				symbol = max(symbol, node.symbol)
			}
		}
	}
	limit := 8*width + 8
	if symbol >= 4 {
		limit = max(limit, int((3+symbol%2)<<(symbol/2-1)))
	}
	return limit
}

type rowDecoder struct {
	ctx        context.Context
	rows       *previewscale.Rows
	transforms []transform
	width      int
	y          int32
	predict    []byte
	predictor  int
}

func (r *rowDecoder) write(data []byte) error {
	for len(data) > 0 {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		// The decoder has retired these pixels from its history and cache.
		// Only prediction needs earlier rows. Skip later transforms on
		// rows that will never contribute to the output.
		line := data[:r.width*4]
		data = data[len(line):]
		needed := r.rows.Needed()
		for i := len(r.transforms) - 1; i >= 0 && (needed || i >= r.predictor); i-- {
			t := r.transforms[i]
			switch t.transformType {
			case transformTypePredictor:
				// Keep the previous predictor output before undoing any
				// subsequent color transforms on the current line.
				n := len(line)
				if r.y == 0 {
					inversePredictor(&t, line, 1)
				} else {
					copy(r.predict[n:], line)
					predictRows(&t, r.predict, r.y, r.y+1)
					line = r.predict[n:]
				}
				copy(r.predict[:n], line)
			case transformTypeCrossColor:
				t.pix = t.pix[4*(r.y>>t.bits)*nTiles(t.oldWidth, t.bits):]
				if i > 0 && r.transforms[i-1].transformType == transformTypeSubtractGreen {
					t.addGreen = true
					i--
				}
				inverseCrossColor(&t, line, 1)
			case transformTypeSubtractGreen:
				inverseSubtractGreen(&t, line, 1)
			case transformTypeColorIndexing:
				if t.bits == 0 {
					inverseColorIndexing(&t, line, 1)
				} else {
					unpackColors(&t, line, r.rows.Current.Pix, 1)
					line = r.rows.Current.Pix
				}
			}
		}
		if needed {
			copy(r.rows.Current.Pix, line)
		}
		r.rows.Commit()
		r.y++
	}
	return nil
}

// Preview expects the same validated payload as Decode.
func Preview(ctx context.Context, data []byte, width, height int, box image.Point) (image.Image, error) {
	src := image.Pt(width, height)
	size := previewscale.Fit(src, box)
	if size == src || width*height < 256*1024 {
		return Decode(data, width, height)
	}
	d := decoder{data: data, preview: &rowDecoder{ctx: ctx, rows: previewscale.NewRows(src, size)}}
	return d.decode(width, height)
}
