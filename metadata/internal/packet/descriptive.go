package packet

import (
	"fmt"
	"slices"

	"github.com/rabenauge/picsetgo/metadata"
)

// FillMissing applies one decoded packet in adapter priority order. Return
// conflicting fields in stable order for the adapter's diagnostic messages.
func FillMissing(dst, src metadata.Fields) []metadata.Field {
	var conflicts []metadata.Field
	for f := range XMPFieldOrder() {
		if values := src[f]; len(values) != 0 {
			if len(dst[f]) == 0 {
				dst[f] = values
			} else if !slices.Equal(dst[f], values) {
				conflicts = append(conflicts, f)
			}
		}
	}
	return conflicts
}

// DescriptiveSource is the normalized view of an EXIF or XMP packet.
// A present field with nil values still occupies its original packet.
type DescriptiveSource struct {
	Standard string
	Fields   metadata.Fields
	Opaque   bool
}

// DescriptiveEdit identifies the packet to change. Index -1 creates a packet.
type DescriptiveEdit struct {
	Index    int
	Standard string
	Changes  metadata.Patch
}

// PlanDescriptiveEdits routes every change to existing copies of the field.
// A new field uses the first packet of its preferred standard, creating one
// if needed. The plan retains patch order within each destination.
func PlanDescriptiveEdits(format, preferred string, sources []DescriptiveSource, patch metadata.Patch, maxRouted int) ([]DescriptiveEdit, error) {
	plan := make([]DescriptiveEdit, len(sources), len(sources)+2)
	first := make(map[string]int)
	byField := make(map[metadata.Field][]int)
	touchesEXIF := false
	for _, change := range patch {
		touchesEXIF = touchesEXIF || SupportsEXIFField(change.Field)
	}
	for i, source := range sources {
		if source.Opaque && (source.Standard == "XMP" || touchesEXIF) {
			return nil, fmt.Errorf("%w: cannot edit opaque %s %s metadata", metadata.ErrUnsupported, format, source.Standard)
		}
		plan[i] = DescriptiveEdit{Index: i, Standard: source.Standard}
		if _, ok := first[source.Standard]; !ok {
			first[source.Standard] = i
		}
		for field := range source.Fields {
			byField[field] = append(byField[field], i)
		}
	}
	for _, standard := range []string{"EXIF", "XMP"} {
		if _, ok := first[standard]; !ok {
			first[standard] = len(plan)
			plan = append(plan, DescriptiveEdit{Index: -1, Standard: standard})
		}
	}

	created := make(map[metadata.Field]bool)
	total := 0
	for _, change := range patch {
		targets := byField[change.Field]
		if len(targets) == 0 && (change.Op != metadata.Remove || created[change.Field]) {
			standard := "XMP"
			if preferred == "EXIF" && SupportsEXIFField(change.Field) {
				standard = "EXIF"
			}
			targets = []int{first[standard]}
			created[change.Field] = true
		}
		total += len(targets)
		if total > maxRouted {
			return nil, fmt.Errorf("%w: too many %s packet edits", metadata.ErrInvalidPatch, format)
		}
		for _, i := range targets {
			plan[i].Changes = append(plan[i].Changes, change)
		}
	}
	active := plan[:0]
	for _, edit := range plan {
		if len(edit.Changes) != 0 {
			active = append(active, edit)
		}
	}
	return active, nil
}
