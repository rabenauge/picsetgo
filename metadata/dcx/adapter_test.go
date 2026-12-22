package dcx_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/dcx"
)

// The directory and headers are accessible, but the raster is offline.
type headersOnly struct{ *bytes.Reader }

func (r headersOnly) ReadAt(buf []byte, off int64) (int, error) {
	if off+int64(len(buf)) > 12+128 {
		return 0, errors.New("read past PCX header")
	}
	return r.Reader.ReadAt(buf, off)
}

func TestReadCompactDirectorySkipsRaster(t *testing.T) {
	b := make([]byte, 12+128+2)
	copy(b, "\xb1\x68\xde\x3a\x0c")
	copy(b[12:], []byte{10, 5, 1, 1, 0, 0, 0, 0, 7})
	b[12+65], b[12+66] = 1, 2
	a := dcx.Adapter{}
	m, err := a.Read(t.Context(), headersOnly{bytes.NewReader(b)})
	if err != nil || m.Width != 8 || m.PageCount != 1 || m.Technical.DPI != nil {
		t.Fatal(m, err)
	}
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), io.Discard, metadata.Patch{{Op: metadata.Set, Field: metadata.XResolution, Values: []string{"400"}}}); err != nil {
		t.Fatal(err)
	}
}
