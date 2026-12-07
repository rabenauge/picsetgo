package amigaraw

import (
	"context"
	"io"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
)

// EncodeContext writes an explicitly described headerless bitmap. Semantic
// palette indices remain unchanged; a needed one-bit mask is the final plane.
// Palette/profile metadata are supplied separately, never guessed from these bytes.
func EncodeContext(ctx context.Context, w io.Writer, r planar.Raster, p planar.Profile, layout string) error {
	return planar.WritePlanar(ctx, w, r, p, layout)
}
