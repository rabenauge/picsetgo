// Package sidecar shares the CLI and browser exchange rules.
package sidecar

import (
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

type Kind string

const (
	JSON Kind = "json"
	XMP  Kind = "xmp"
)

func (k Kind) Export(m *metadata.Metadata) ([]byte, error) {
	switch k {
	case JSON:
		return metadata.ExportJSON(m)
	case XMP:
		return xmp.Export(m)
	default:
		return nil, fmt.Errorf("unknown sidecar type %q", k)
	}
}

// Import requests the current target only for XMP conflict resolution.
// JSON keeps its original replacement semantics, including frame fields.
func (k Kind) Import(r *metadata.Registry, data []byte, mode metadata.MergeMode, readTarget func() (*metadata.Metadata, error)) (metadata.Patch, []string, error) {
	switch k {
	case JSON:
		patch, err := metadata.ImportJSON(data)
		return patch, nil, err
	case XMP:
		src, err := xmp.Parse(data)
		if err != nil {
			return nil, nil, err
		}
		dst, err := readTarget()
		if err != nil {
			return nil, nil, err
		}
		plan, err := xmp.PlanImport(r, src, dst, mode)
		return plan.Patch, src.Warnings, err
	default:
		return nil, nil, fmt.Errorf("unknown sidecar type %q", k)
	}
}
