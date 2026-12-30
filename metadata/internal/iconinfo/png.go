// Package iconinfo reports the technical properties of embedded icon streams.
package iconinfo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/png"

	"github.com/rabenauge/picsetgo/metadata"
)

// PNG inspects only the header, palette and transparency declarations.
func PNG(data []byte) (*metadata.TechnicalMetadata, int, int, error) {
	if len(data) < 33 || string(data[12:16]) != "IHDR" || data[25] > 6 {
		return nil, 0, 0, errors.New("invalid embedded PNG header")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	colorType := data[25]
	t := &metadata.TechnicalMetadata{Compression: "DEFLATE", Lossless: new(true), Interlaced: new(data[28] != 0), HasAlpha: new(colorType == 4 || colorType == 6)}
	if *t.HasAlpha {
		t.AlphaMode = "Straight"
	}
	t.ColorModel = [...]string{"Gray", "", "RGB", "Indexed", "GrayAlpha", "", "RGBA"}[colorType]
	t.SetChannels([...]int{1, 0, 3, 1, 2, 0, 4}[colorType], int(data[24]))
	for off := 33; len(data)-off >= 12; {
		n := binary.BigEndian.Uint32(data[off:])
		if uint64(n) > uint64(len(data)-off-12) {
			break
		}
		switch string(data[off+4 : off+8]) {
		case "PLTE":
			if colorType == 3 && n <= 768 {
				t.PaletteSize = int(n) / 3
			}
		case "tRNS":
			t.HasAlpha, t.AlphaMode = new(true), "Color key"
			if colorType == 3 {
				t.AlphaMode = "Palette"
			}
		case "IDAT", "IEND":
			return t, cfg.Width, cfg.Height, nil
		}
		off += 12 + int(n)
	}
	return t, cfg.Width, cfg.Height, nil
}
