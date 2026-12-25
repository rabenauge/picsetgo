package metadata

import "github.com/rabenauge/picsetgo/internal/pxrfile"

// PXRMetadata describes a Pixar Raster header, including the tile geometry,
// original channel mask, storage code, label and canvas offsets.
type PXRMetadata = pxrfile.Header
