package packet

import (
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

// ValidateTextPatch bounds the number and size of descriptive edits and
// checks that their strings can be represented in XMP. Native tag constraints
// can depend on the source file and are checked by the selected writer.
func ValidateTextPatch(c metadata.Capabilities, p metadata.Patch, maxItems, maxBytes int) error {
	if len(p) > maxItems {
		return fmt.Errorf("%w: too many %s changes", metadata.ErrInvalidPatch, c.Format)
	}
	count, size := 0, 0
	for _, change := range p {
		if len(change.Values) > maxItems-count {
			return fmt.Errorf("%w: too many %s text values", metadata.ErrInvalidPatch, c.Format)
		}
		count += len(change.Values)
		for _, v := range change.Values {
			if len(v) > maxBytes-size {
				return fmt.Errorf("%w: %s metadata size limit", metadata.ErrInvalidPatch, c.Format)
			}
			size += len(v)
			if err := ValidateXMPText(v); err != nil {
				return err
			}
		}
	}
	return c.Validate(p)
}
