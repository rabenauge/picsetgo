package psd_test

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

// A one-pixel composite following a nonempty layer/mask section.
func document(version, channels, depth, mode, compression uint16, pixels []byte) []byte {
	be := binary.BigEndian
	data := append([]byte("8BPS"), 0, byte(version), 0, 0, 0, 0, 0, 0)
	data = be.AppendUint16(data, channels)
	data = be.AppendUint32(data, 1)
	data = be.AppendUint32(data, 1)
	data = be.AppendUint16(data, depth)
	data = be.AppendUint16(data, mode)
	data = be.AppendUint32(data, 0)
	data = be.AppendUint32(data, 0)
	if version == 2 {
		data = be.AppendUint64(data, 8)
	} else {
		data = be.AppendUint32(data, 8)
	}
	data = append(data, make([]byte, 8)...)
	return append(be.AppendUint16(data, compression), pixels...)
}

func TestCompositeImport(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want color.Color
	}{
		{"raw PSD with an auxiliary channel", document(1, 4, 8, 3, 0, []byte{193, 81, 19, 127}), color.NRGBA{193, 81, 19, 255}},
		{"PackBits PSB gray16", document(2, 1, 16, 1, 1, []byte{0, 0, 0, 3, 1, 0x12, 0x34}), color.Gray16{Y: 0x1234}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := picsetgo.Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "psd" || img.Bounds() != image.Rect(0, 0, 1, 1) || img.At(0, 0) != tc.want {
				t.Fatalf("format %s, bounds %v, pixel %#v; want %#v", img.Format, img.Bounds(), img.At(0, 0), tc.want)
			}
		})
	}
}

func TestInvalidComposite(t *testing.T) {
	for _, data := range [][]byte{
		document(1, 3, 8, 3, 0, nil), document(1, 3, 8, 3, 2, nil),
		document(1, 3, 1, 3, 0, []byte{0, 0, 0}), document(1, 3, 32, 3, 0, nil),
		document(2, 1, 8, 1, 1, []byte{0xff, 0xff, 0xff, 0xff}),
	} {
		_, err := picsetgo.Decode(data)
		var de *picsetgo.DecodeError
		if !errors.As(err, &de) || de.Format != "psd" {
			t.Fatalf("want PSD decode error, got %v", err)
		}
	}
}

func TestImportReportCompositeChannels(t *testing.T) {
	for _, tc := range []struct {
		data []byte
		code string
	}{
		{document(1, 4, 8, 3, 0, []byte{193, 81, 19, 127}), "channels"},
		{layerDocument([]byte{22, 33, 44, 255}, -2, 256), "composite"},
	} {
		img, err := picsetgo.Decode(tc.data)
		if err != nil {
			t.Fatal(err)
		}
		r := img.ImportReport(tc.data)
		if len(r.Findings) != 1 || r.Findings[0].Code != tc.code {
			t.Error(r)
		}
	}
}
