package amigaicon

import (
	"bytes"
	"errors"
	"fmt"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/workbench"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/iconinfo"
)

// Preserve state order within a representation. As in the decoder, prefer
// ARGB over GlowIcon, NewIcon and the classic fallback.
func add(m *metadata.Metadata, variant string, state, w, h, off, size int, t *metadata.TechnicalMetadata) {
	p := metadata.PreviewInfo{Type: metadata.PreviewIcon, Format: variant, Source: variant + "." + [2]string{"normal", "selected"}[state], Width: w, Height: h}
	if size > 0 {
		p.Offset, p.Size = new(int64(off)), int64(size)
	}
	if variant == "pngicon" {
		p.Format = "png"
	}
	m.Previews = append(m.Previews, p)
	if m.Variant != variant && m.Variant != "argb" {
		m.Variant, m.Width, m.Height, m.Technical = variant, w, h, t
	}
}

func inspectPNG(m *metadata.Metadata, b []byte) error {
	remaining := maxText
	visit := func(raw []byte) {
		if len(raw) > remaining || len(m.Native) >= 65536 {
			remaining = -1
			return
		}
		remaining -= len(raw)
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "PNG", Name: "icOn", Data: bytes.Clone(raw)})
	}
	offset := 0
	for i := range 2 {
		n, _ := workbench.ScanPNG(b[offset:], false, visit)
		if remaining < 0 {
			return fmt.Errorf("%w: Workbench PNG metadata limit", metadata.ErrUnsupported)
		}
		if n == 0 {
			break
		}
		t, w, h, err := iconinfo.PNG(b[offset : offset+n])
		if err == nil {
			add(m, "pngicon", i, w, h, offset, n, t)
		} else {
			m.Warnings = append(m.Warnings, err.Error())
		}
		offset += n
	}
	if len(m.Previews) == 0 {
		return errors.New("no readable Workbench PNG header")
	}
	return nil
}

func newIcon(m *metadata.Metadata, state int, b []byte) bool {
	if len(b) < 5 || len(b) > 123 || b[0] != 'B' && b[0] != 'C' || b[3] < 0x21 || b[3] > 0x60 || b[4] < 0x21 || b[4] > 0x60 {
		return false
	}
	w, h := int(b[1])-0x21, int(b[2])-0x21
	n := (int(b[3])-0x21)<<6 | (int(b[4]) - 0x21)
	if w < 1 || w > 93 || h < 1 || h > 93 || n < 1 || n > 512 {
		return false
	}
	t := &metadata.TechnicalMetadata{Lossless: new(true), ColorModel: "Indexed", PaletteSize: n, HasAlpha: new(b[0] == 'B'), Compression: "NewIcon"}
	t.SetChannels(1, max(1, bits.Len(uint(n-1))))
	// NewIcon payloads span multiple length-prefixed ToolTypes records.
	add(m, "newicon", state, w, h, 0, 0, t)
	return true
}

func inspectForm(m *metadata.Metadata, b []byte, off int) error {
	bad := errors.New("invalid Workbench FORM ICON")
	if len(b)-off < 12 || string(b[off+8:off+12]) != "ICON" {
		return bad
	}
	n := uint64(be.Uint32(b[off+4:]))
	if n < 4 || n > uint64(len(b)-off-8) {
		return bad
	}
	end := off + 8 + int(n)
	w, h, glow, argb := 0, 0, 0, 0
	off += 12
	for count := 0; off < end; count++ {
		if count >= 65536 || end-off < 8 {
			return bad
		}
		kind := string(b[off : off+4])
		n := uint64(be.Uint32(b[off+4:]))
		off += 8
		if n+n%2 > uint64(end-off) {
			return bad
		}
		raw := b[off : off+int(n)]
		switch kind {
		case "FACE":
			if w != 0 || len(raw) < 6 {
				return bad
			}
			w, h = int(raw[0])+1, int(raw[1])+1
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "FORM ICON", Name: "FACE", Data: bytes.Clone(raw[:6])})
		case "ARGB":
			if w == 0 || argb >= 2 || len(raw) <= 10 || be.Uint32(raw) != 1 {
				return bad
			}
			size := uint64(be.Uint32(raw[4:]))
			if size != n-10 && size+1 != n-10 {
				return bad
			}
			t := &metadata.TechnicalMetadata{Lossless: new(true), ColorModel: "RGBA", HasAlpha: new(true), Compression: "DEFLATE", AlphaMode: "Straight"}
			t.SetChannels(4, 8)
			add(m, "argb", argb, w, h, off, len(raw), t)
			argb++
		case "IMAG":
			if w == 0 || glow >= 2 || len(raw) < 10 || raw[2]&^byte(3) != 0 || raw[3] > 1 || raw[5] < 1 || raw[5] > 8 {
				return bad
			}
			size := 11 + int(be.Uint16(raw[6:]))
			if raw[2]&2 != 0 {
				if raw[4] > 1 {
					return bad
				}
				size += 1 + int(be.Uint16(raw[8:]))
			}
			if size != len(raw) {
				return bad
			}
			t := &metadata.TechnicalMetadata{Lossless: new(true), ColorModel: "Indexed", PaletteSize: int(raw[1]) + 1, HasAlpha: new(raw[2]&1 != 0), Compression: [2]string{"None", "RLE"}[raw[3]]}
			t.SetChannels(1, int(raw[5]))
			add(m, "glowicon", glow, w, h, off, len(raw), t)
			glow++
		}
		off += int(n + n%2)
	}
	return nil
}
