package metadata

import (
	"github.com/rabenauge/picsetgo/internal/serfile"
	"github.com/rabenauge/picsetgo/internal/xisffile"
)

// SERMetadata describes the sequence and the selected frame.
type SERMetadata serfile.Info

// XISFMetadata holds properties and FITS keywords for one XISF image.
type XISFMetadata xisffile.Info
