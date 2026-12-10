package tga

import (
	"context"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

// newAttributesType determines the initial attributes type when adding an
// extension to a parsed document. Existing extensions keep their original byte.
func (d *document) newAttributesType(ctx context.Context) (byte, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	kind := d.data[2]
	depth := d.data[16]
	samples := d.raster
	rle := kind >= 9
	if kind == 1 || kind == 9 {
		// Check the entire stored palette including unused entries. The extension
		// would apply to these colors as well if a palette editor used them later.
		depth, samples, rle = d.data[7], d.palette, false
	}

	var alphaBits byte
	switch {
	case depth == 32 || (kind == 3 || kind == 11) && depth == 16:
		alphaBits = 8
	case depth == 15 || depth == 16:
		alphaBits = 1
	}
	declared := d.data[17] & 15
	switch {
	case declared != 0 && declared == alphaBits:
		return 3, nil // Conventional, useful alpha.
	case declared != 0:
		return 2, nil // Undefined attributes that must be retained.
	case alphaBits == 8:
		// Some legacy readers use the final byte even when the descriptor
		// declares no attributes. Both interpretations agree for opaque samples.
		if err := checkOpaqueSamples(ctx, samples, int(depth)/8, rle); err != nil {
			return 0, err
		}
	}
	return 0, nil
}

// The parser has already validated each RLE packet and the exact raster extent.
func checkOpaqueSamples(ctx context.Context, samples []byte, stride int, rle bool) error {
	for len(samples) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n := min(len(samples), 64<<10) // Raw strides are two or four bytes.
		if rle {
			_, stored := rlePacketCounts(samples[0])
			samples = samples[1:]
			n = stored * stride
		}
		for i := stride - 1; i < n; i += stride {
			if samples[i] != 255 {
				return fmt.Errorf("%w: TGA has nonopaque samples but declares no alpha bits", metadata.ErrUnsupported)
			}
		}
		samples = samples[n:]
	}
	return nil
}
