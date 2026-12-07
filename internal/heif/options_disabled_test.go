//go:build !libheif || !cgo

package heif_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/formats/heic"
)

func TestDecodeOptionsDisabledBackend(t *testing.T) {
	data := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")
	d := heic.Decoder{}
	_, e1 := d.DecodeConfig(data, nil)
	_, e2 := d.DecodeWithOptions(data, nil)
	_, e3 := heic.DecodeConfig(bytes.NewReader(data))
	for _, err := range []error{e1, e2, e3} {
		if err == nil || !strings.Contains(err.Error(), "-tags libheif") || !strings.Contains(err.Error(), "CGO_ENABLED=1") {
			t.Fatal("missing setup error", err)
		}
	}
}
