// Package retro inspects Atari, Commodore, Macintosh and ZX Spectrum screen files
// without rendering pixels. Several raw layouts are identified by size alone.
package retro

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/macpaintfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter reads screen layouts by registry key. [RewriteAtari] and
// [RewriteScreen] provide separate, format-specific component edits.
type Adapter struct{ Format string }

func (a Adapter) Capabilities() metadata.Capabilities {
	c := metadata.Capabilities{Format: a.Format}
	switch a.Format {
	case "macpaint":
		c.CanRead, c.SupportsRawMetadata = true, true
		c.SupportedStandards = []string{"MacPaint", "MacBinary"}
	case "artstudio", "degas", "doodle", "koala", "neochrome", "atari8-scr", "zxspectrum-scr":
		c.CanRead = true
		c.SupportedStandards = []string{strings.ToUpper(a.Format)}
	}
	switch a.Format {
	case "degas", "neochrome":
		c.NativeEdit = "palette"
	case "koala", "artstudio", "doodle", "zxspectrum-scr":
		c.NativeEdit = "screen"
	}
	return c.Describe()
}

const maxScreen = 1 << 20 // Allow padding and no-op packets in compressed DEGAS files.

// Detect checks a prefix and exact file length. Compressed DEGAS needs a
// complete packet walk because a header alone can also match raw screens.
func Detect(src io.ReaderAt, size int64, header []byte) (string, error) {
	if src == nil || size < 4 || size > maxScreen || len(header) < 4 {
		return "", nil
	}
	if size >= macpaintfile.MinSize && header[0] == 0 && header[1] <= 63 {
		data := header
		if int64(len(header)) != size {
			data = make([]byte, size)
			if _, err := src.ReadAt(data, 0); err != nil {
				return "", err
			}
		}
		if macpaintfile.Match(data) {
			return "macpaint", nil
		}
	}
	mode := binary.BigEndian.Uint16(header)
	if mode&0x8000 != 0 && mode&3 < 3 && size > 34 {
		b := make([]byte, size-34)
		if _, err := src.ReadAt(b, 34); err != nil {
			return "", err
		}
		if bitplane.WalkDEGAS(b, nil, 32000) == nil {
			return "degas", nil
		}
	}
	switch size {
	case 32034, 32066:
		if mode&0x8000 == 0 && mode&3 < 3 {
			return "degas", nil
		}
	case 32128:
		if mode == 0 && binary.BigEndian.Uint16(header[2:]) <= 2 {
			return "neochrome", nil
		}
	case 960, 1024:
		return "atari8-scr", nil
	case 6912:
		return "zxspectrum-scr", nil
	case 10001, 10003:
		return "koala", nil
	case 9000, 9001, 9002, 9003:
		return "artstudio", nil
	case 9009:
		if mode == 0x0020 {
			return "artstudio", nil
		}
	case 9218:
		if mode == 0x005c {
			return "doodle", nil
		}
	}
	return "", nil
}

// Read uses at most maxScreen+1 input bytes and retains only descriptors.
func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src == nil || !a.Capabilities().CanRead {
		return nil, metadata.ErrUnsupported
	}
	b, err := io.ReadAll(io.LimitReader(streamio.WithContext(ctx, src), maxScreen+1))
	if err != nil {
		return nil, err
	}
	key, err := Detect(bytes.NewReader(b), int64(len(b)), b)
	if err != nil {
		return nil, err
	}
	if key != a.Format {
		return nil, fmt.Errorf("invalid %s screen", a.Format)
	}
	r := &metadata.RetroMetadata{}
	tech := &metadata.TechnicalMetadata{FileSize: int64(len(b)), ColorModel: "indexed"}
	m := &metadata.Metadata{Format: key, Retro: r, Technical: tech}
	switch key {
	case "macpaint":
		f, _ := macpaintfile.Parse(b) // Detect validated the entire data fork.
		r.Platform, r.DisplayMode = "Macintosh", "monochrome"
		r.NativeWidth, r.NativeHeight = macpaintfile.Width, macpaintfile.Height
		tech.SetChannels(1, 1)
		tech.FormatVersion = fmt.Sprint(f.Version)
		tech.ColorModel, tech.ByteOrder, tech.Compression = "Gray", "big", "PackBits"
		tech.MIMEType = "image/x-macpaint"
		tech.HasAlpha, tech.Lossless = new(false), new(true)
		if f.Offset > 0 {
			m.Variant = "MacBinary"
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "MacBinary", Name: "header", Data: bytes.Clone(b[:128])})
		}
		if f.Patterns != nil {
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "MacPaint", Name: "patterns", Data: bytes.Clone(f.Patterns)})
		}
		component(r, "bitmap", f.Offset+macpaintfile.HeaderSize, len(f.Raster))
	case "degas", "neochrome":
		atariST(m, b)
	case "atari8-scr":
		r.Platform, r.DisplayMode = "Atari 8-bit", "Graphics 0"
		r.NativeWidth, r.NativeHeight = 320, 192
		r.CellWidth, r.CellHeight = 8, 8
		component(r, "screen", 0, 960)
	case "zxspectrum-scr":
		r.Platform, r.DisplayMode = "ZX Spectrum", "standard"
		r.NativeWidth, r.NativeHeight = 256, 192
		r.CellWidth, r.CellHeight = 8, 8
		component(r, "bitmap", 0, 6144)
		component(r, "attributes", 6144, 768)
	default:
		commodore(r, key, b)
	}
	m.Width, m.Height = r.NativeWidth, r.NativeHeight
	if key == "koala" {
		m.Width = 320 // The decoder doubles each logical pixel horizontally.
		tech.PixelAspectRatio = new(2.0)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.WithDetails(), nil
}

func component(r *metadata.RetroMetadata, name string, offset, size int) {
	r.NativeComponents = append(r.NativeComponents, metadata.NativeComponent{Name: name, Offset: new(int64(offset)), Size: new(int64(size))})
}

func atariST(m *metadata.Metadata, b []byte) {
	r := m.Retro
	r.Platform = "Atari ST"
	off, bitmap := 2, 34
	if m.Format == "neochrome" {
		off, bitmap = 4, 128
	}
	word := binary.BigEndian.Uint16(b[off-2:])
	mode := word & 3
	r.ModeID = new(uint32(word))
	r.DisplayMode = [3]string{"low", "medium", "high"}[mode]
	r.NativeWidth = [3]int{320, 640, 640}[mode]
	r.NativeHeight = [3]int{200, 200, 400}[mode]
	r.Bitplanes = [3]int{4, 2, 1}[mode]
	m.Technical.ByteOrder = "big"
	m.Technical.BitsPerPixel = r.Bitplanes
	component(r, "palette", off, 32)
	if word&0x8000 != 0 {
		m.Technical.Compression = "PackBits"
		// A trailer may follow compressed data, so do not claim its size.
	} else {
		component(r, "bitplanes", bitmap, 32000)
	}
	scale := func(v uint16) uint16 { return (v & 7) * 255 / 7 }
	for i := range 16 {
		w := binary.BigEndian.Uint16(b[off+2*i:])
		r.ColorRegisters = append(r.ColorRegisters, metadata.ColorRegister{Index: uint16(i), Value: uint32(w)})
		if i < 1<<r.Bitplanes {
			r.Palette = append(r.Palette, fmt.Sprintf("#%02x%02x%02xff", scale(w>>8), scale(w>>4), scale(w)))
		}
	}
	if mode == 2 {
		r.Palette = []string{"#000000ff", "#ffffffff"}
		if m.Format == "degas" && r.ColorRegisters[0].Value&1 != 0 {
			r.Palette[0], r.Palette[1] = r.Palette[1], r.Palette[0]
		}
	}
	m.Technical.PaletteSize = len(r.Palette)
}

func commodore(r *metadata.RetroMetadata, key string, b []byte) {
	r.Platform, r.Chipset, r.DisplayMode = "Commodore 64", "VIC-II", "hires bitmap"
	r.NativeWidth, r.NativeHeight = 320, 200
	r.CellWidth, r.CellHeight = 8, 8
	off := 0
	switch len(b) {
	case 9002, 9003, 9009, 9218, 10003:
		off = 2
		r.LoadAddress = new(uint32(binary.LittleEndian.Uint16(b)))
	}
	if key == "doodle" {
		component(r, "screen", 2, 1000)
		component(r, "bitmap", 1026, 8000)
		return
	}
	component(r, "bitmap", off, 8000)
	component(r, "screen", off+8000, 1000)
	if key == "koala" {
		r.NativeWidth, r.CellWidth, r.DisplayMode = 160, 4, "multicolor bitmap"
		component(r, "colorRAM", off+9000, 1000)
		r.BackgroundColor = new(uint16(b[off+10000] & 15))
	} else if len(b)-off == 9001 {
		r.BorderColor = new(uint16(b[off+9000] & 15))
	}
}
