package metadata

import "github.com/rabenauge/picsetgo/internal/fits"

// FITSMetadata describes the selected astronomical image. HDU is the
// zero-based unit number including empty units and tables. Keywords contains
// all values of each card name in order. PrimaryKeywords keeps the primary
// header separate for an extension.
type FITSMetadata fits.Info
