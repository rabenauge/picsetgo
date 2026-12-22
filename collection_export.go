package picsetgo

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
)

// Export encodes one selected raster through the standard encoder registry.
// As with Encode, native container metadata is not copied implicitly.
func (c *Collection) Export(index int, w io.Writer, format string, options *EncodeOptions) error {
	img, err := c.Decode(index)
	if err != nil {
		return err
	}
	return Encode(w, img, format, options)
}

// ExportAll streams one file per entry to a ZIP archive in index order.
// Numeric filenames keep untrusted layer and part names out of paths.
// Discard the destination if an entry fails.
func (c *Collection) ExportAll(w io.Writer, format string, options *EncodeOptions) error {
	if nilInterface(w) {
		return errors.New("nil archive destination")
	}
	count := c.Len()
	if count == 0 {
		return os.ErrClosed
	}
	info, err := ExportFormat(format)
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for i := range count {
		name := fmt.Sprintf("%05d%s", i, info.Extensions[0])
		dst, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			return err
		}
		if err := c.Export(i, dst, info.Format, options); err != nil {
			return fmt.Errorf("entry %d: %w", i, err)
		}
	}
	return z.Close()
}
