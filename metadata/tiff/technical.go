package tiff

import (
	"encoding/binary"
	"github.com/rabenauge/picsetgo/metadata"
)

// Only inspect the selected page, including its extra sample declarations.
// Additional channels can be spot colors, so channel count alone cannot
// establish the presence of alpha.
func (d *document) technical(p *directory) *metadata.TechnicalMetadata {
	t := &metadata.TechnicalMetadata{FileSize: int64(len(d.data)), ByteOrder: "little", FormatVersion: "42"}
	if d.order == binary.BigEndian {
		t.ByteOrder = "big"
	}
	if d.big {
		t.FormatVersion = "43"
	}
	var bits, extra entry
	compression, channels := uint64(1), uint64(1)
	for _, e := range p.entries {
		switch e.tag {
		case 258:
			bits = e
		case 259:
			compression = d.scalar(e)
		case 262:
			t.ColorModel = map[uint64]string{0: "Gray", 1: "Gray", 2: "RGB", 3: "Indexed", 4: "Mask", 5: "Separated", 6: "YCbCr", 8: "Lab", 9: "Lab", 32803: "CFA"}[d.scalar(e)]
		case 277:
			channels = d.scalar(e)
		case 320:
			if e.typ == 3 && e.count%3 == 0 {
				t.PaletteSize = int(e.count / 3)
			}
		case 338:
			extra = e
		}
	}
	if channels > 0 && channels <= 65535 {
		t.ChannelCount = int(channels)
		if bits.typ == 3 && bits.count == channels {
			depths := make([]int, channels)
			for i := range depths {
				depths[i] = int(d.order.Uint16(bits.data[2*i:]))
			}
			t.SetChannelDepths(depths...)
		} else if bits.tag == 0 {
			t.SetChannels(int(channels), 1)
		}
		if extra.tag == 0 || extra.typ == 3 && extra.count <= channels {
			t.HasAlpha = new(false)
			for i := range extra.count {
				a := d.order.Uint16(extra.data[2*i:])
				if a == 1 || a == 2 {
					t.HasAlpha = new(true)
					t.AlphaMode = map[uint16]string{1: "Premultiplied", 2: "Straight"}[a]
					break
				}
			}
		}
	}
	t.Compression = map[uint64]string{1: "None", 2: "CCITT RLE", 3: "CCITT Group 3", 4: "CCITT Group 4", 5: "LZW", 6: "JPEG", 7: "JPEG", 8: "DEFLATE", 32773: "PackBits", 32946: "DEFLATE", 34712: "JPEG 2000", 50000: "Zstandard", 50001: "WebP"}[compression]
	switch compression {
	case 1, 2, 3, 4, 5, 8, 32773, 32946, 50000:
		t.Lossless = new(true)
	}
	return t
}
