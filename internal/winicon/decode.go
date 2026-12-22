// Package winicon reads Windows ICO and CUR directories and their PNG or DIB images.
package winicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sort"
	"strings"

	"github.com/rabenauge/picsetgo"
	dibdecode "github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Format identifies the ICO or CUR directory header. The CUR prefix also
// occurs in TGA files, so registry detection needs the directory as well.
func Format(data []byte) string {
	if len(data) < 4 {
		return ""
	}
	switch string(data[:4]) {
	case "\x00\x00\x01\x00":
		return "ico"
	case "\x00\x00\x02\x00":
		return "cur"
	}
	return ""
}

type entry struct {
	index, offset int
	width, height int
	depth         uint16
	hotspot       image.Point
	data          []byte
}

func directoryCount(data []byte) int {
	if len(data) < 6 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count > (len(data)-6)/16 {
		return 0
	}
	return count
}

func readEntry(data []byte, count, i int, format string) (entry, error) {
	dir := data[6+i*16 : 6+(i+1)*16]
	width, height := int(dir[0]), int(dir[1])
	if width == 0 {
		width = 256
	}
	if height == 0 {
		height = 256
	}
	size := uint64(binary.LittleEndian.Uint32(dir[8:12]))
	offset := uint64(binary.LittleEndian.Uint32(dir[12:16]))
	if size == 0 || offset < uint64(6+count*16) || offset > uint64(len(data)) || size > uint64(len(data))-offset {
		return entry{}, fmt.Errorf("invalid %s image %d offset or size", strings.ToUpper(format), i)
	}
	e := entry{index: i, width: width, height: height, offset: int(offset), data: data[int(offset):int(offset+size)]}
	if format == "ico" {
		e.depth = binary.LittleEndian.Uint16(dir[6:8])
	} else {
		e.hotspot = image.Pt(int(binary.LittleEndian.Uint16(dir[4:6])), int(binary.LittleEndian.Uint16(dir[6:8])))
		if e.hotspot.X >= width || e.hotspot.Y >= height {
			return entry{}, fmt.Errorf("CUR image %d hotspot %v outside %dx%d", i, e.hotspot, width, height)
		}
	}
	return e, nil
}

// MatchCursor checks the directory because a common truecolor TGA starts
// with the same four bytes. A damaged entry may precede a readable one.
func MatchCursor(data []byte) bool {
	if Format(data) != "cur" {
		return false
	}
	count := directoryCount(data)
	for i := 0; i < count; i++ {
		e, err := readEntry(data, count, i, "cur")
		if err != nil || len(e.data) < 4 {
			continue
		}
		if bytes.HasPrefix(e.data, []byte(pngMagic)) {
			return true
		}
		switch binary.LittleEndian.Uint32(e.data[:4]) {
		case 12, 40, 52, 56, 108, 124: // CORE, INFO, bitfield, V4 and V5 DIB headers.
			return true
		}
	}
	return false
}

type selected[T any] struct {
	entry
	value    T
	format   string
	count    int
	warnings []string
}

// Decode returns the largest readable rendition. CUR hotspots belong to the
// selected directory entry and are measured from its top left corner.
func Decode(data []byte) (*picsetgo.Image, error) {
	return DecodeLimited(data, picsetgo.DecodeLimits{}, 0)
}

// DecodeLimited checks each fallback rendition against the remaining budget.
// Used accounts for source images already retained by an animated cursor.
func DecodeLimited(data []byte, limits picsetgo.DecodeLimits, used int64) (*picsetgo.Image, error) {
	s, err := selectEntry(data, func(e entry) (image.Image, error) {
		cfg, err := decodeConfig(e)
		if err != nil {
			return nil, err
		}
		n, err := limits.RasterBytes(cfg)
		if err != nil {
			return nil, err
		}
		if err = limits.CheckBytes(used + int64(n)); err != nil {
			return nil, err
		}
		return decodePixels(e)
	})
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"width": s.width, "height": s.height, "imageCount": s.count}
	if s.format == "cur" {
		meta["hotspotX"], meta["hotspotY"] = s.hotspot.X, s.hotspot.Y
	}
	return &picsetgo.Image{Image: s.value, Format: s.format, Warnings: s.warnings, Meta: meta}, nil
}

// DecodeConfig selects a rendition using its directory and image header only.
// A damaged raster can cause Decode to fall back to a smaller entry.
func DecodeConfig(data []byte) (image.Config, error) {
	s, err := selectEntry(data, decodeConfig)
	return s.value, err
}

// Inspect returns the same rendition as DecodeConfig and its CUR hotspot,
// when present. It only inspects the directory and image headers.
func Inspect(data []byte) (image.Config, *image.Point, error) {
	s, err := selectEntry(data, decodeConfig)
	if err != nil {
		return image.Config{}, nil, err
	}
	if s.format == "cur" {
		return s.value, &s.hotspot, nil
	}
	return s.value, nil, nil
}

func selectEntry[T any](data []byte, read func(entry) (T, error)) (selected[T], error) {
	var result selected[T]
	if len(data) > imagelimit.MaxBytes {
		return result, picsetgo.ErrInputTooLarge
	}
	format := Format(data)
	if format == "" {
		return result, errors.New("not an ICO or CUR image")
	}
	label := strings.ToUpper(format)
	if len(data) < 6 {
		return result, fmt.Errorf("truncated %s header", label)
	}
	count := directoryCount(data)
	if count == 0 {
		return result, fmt.Errorf("invalid or truncated %s directory", label)
	}
	entries := make([]entry, 0, count)
	var firstErr error
	for i := 0; i < count; i++ {
		e, err := readEntry(data, count, i, format)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		entries = append(entries, e)
	}
	// Prefer the largest image. ICO can break ties by declared depth; CUR
	// uses those directory fields for its hotspot. Preserve order on ties.
	sort.SliceStable(entries, func(i, j int) bool {
		ai, aj := entries[i].width*entries[i].height, entries[j].width*entries[j].height
		if ai != aj {
			return ai > aj
		}
		return entries[i].depth > entries[j].depth
	})
	var failed map[[4]int]struct{}
	for _, e := range entries {
		// Directory entries may share the same underlying bitmap.
		key := [4]int{e.offset, len(e.data), e.width, e.height}
		if _, seen := failed[key]; seen {
			continue
		}
		value, err := read(e)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return result, err
		}
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s image %d (%dx%d): %w", label, e.index, e.width, e.height, err)
			}
			if failed == nil {
				failed = make(map[[4]int]struct{})
			}
			failed[key] = struct{}{}
			continue
		}
		result = selected[T]{entry: e, value: value, format: format, count: count}
		if firstErr != nil {
			result.warnings = []string{fmt.Sprintf("%v; using %s image %d (%dx%d)", firstErr, label, e.index, e.width, e.height)}
		}
		return result, nil
	}
	return result, fmt.Errorf("no decodable %s image: %w", label, firstErr)
}

const pngMagic = "\x89PNG\r\n\x1a\n"

func decodeConfig(e entry) (image.Config, error) {
	if bytes.HasPrefix(e.data, []byte(pngMagic)) {
		return pngConfig(e)
	}
	cfg, err := dibdecode.DecodeConfig(bytes.NewReader(e.data), dibdecode.Options{IconSize: image.Pt(e.width, e.height)})
	if err == nil {
		// Applying the AND mask promotes every indexed image to straight RGBA.
		cfg.ColorModel = color.NRGBAModel
	}
	return cfg, err
}

func pngConfig(e entry) (image.Config, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(e.data))
	if err != nil {
		return image.Config{}, err
	}
	if cfg.Width != e.width || cfg.Height != e.height {
		return image.Config{}, errors.New("PNG dimensions do not match directory")
	}
	return cfg, nil
}

func decodePixels(e entry) (image.Image, error) {
	if bytes.HasPrefix(e.data, []byte(pngMagic)) {
		if _, err := pngConfig(e); err != nil {
			return nil, err
		}
		return png.Decode(bytes.NewReader(e.data))
	}
	return decodeDIB(e)
}

func decodeDIB(e entry) (image.Image, error) {
	decoded, err := dibdecode.Decode(e.data, dibdecode.Options{IconSize: image.Pt(e.width, e.height)})
	if err != nil {
		return nil, err
	}
	maskStride, err := dibdecode.Stride(e.width, 1)
	if err != nil {
		return nil, err
	}
	maskBytes, err := imagelimit.Bytes(maskStride, e.height)
	if err != nil {
		return nil, err
	}
	remaining := len(e.data) - decoded.PixelEnd
	hasMask := remaining >= maskBytes
	// Only complete omission is permitted at 32 bpp, never a partial AND mask.
	if !hasMask && (decoded.BitCount != 32 || remaining != 0) {
		return nil, errors.New("truncated transparency mask")
	}
	img, ok := decoded.Image.(*image.NRGBA)
	if !ok {
		img = image.NewNRGBA(decoded.Image.Bounds())
		draw.Draw(img, img.Bounds(), decoded.Image, image.Point{}, draw.Src)
	}
	if decoded.LegacyAlpha {
		anyAlpha := false
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] != 0 {
				anyAlpha = true
				break
			}
		}
		if !anyAlpha {
			for i := 3; i < len(img.Pix); i += 4 {
				img.Pix[i] = 255
			}
		}
	}
	if hasMask {
		for y := range e.height {
			line := e.data[decoded.PixelEnd+(e.height-1-y)*maskStride:][:maskStride]
			pixels := img.Pix[y*img.Stride:][:e.width*4]
			for x := range e.width {
				if line[x/8]&(1<<uint(7-x%8)) != 0 {
					pixels[4*x+3] = 0
				}
			}
		}
	}
	return img, nil
}

// CollectionEntries keeps the directory order. A broken rendition cannot
// silently select a different size or hotspot.
func CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	format, count := Format(data), directoryCount(data)
	if count == 0 || format == "" {
		return nil, errors.New("invalid icon directory")
	}
	entries := make([]picsetgo.CollectionEntry, count)
	for i := range entries {
		e, err := readEntry(data, count, i, format)
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryIcon, SourceIndex: i, Width: e.width, Height: e.height, HotspotX: e.hotspot.X, HotspotY: e.hotspot.Y}
		entries[i] = picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			if err != nil {
				return nil, err
			}
			cfg, decodeErr := decodeConfig(e)
			if decodeErr != nil {
				return nil, decodeErr
			}
			if _, decodeErr = l.RasterBytes(cfg); decodeErr != nil {
				return nil, decodeErr
			}
			pixels, decodeErr := decodePixels(e)
			if decodeErr != nil {
				return nil, decodeErr
			}
			meta := map[string]any{"width": e.width, "height": e.height, "imageCount": count, "imageIndex": i}
			if format == "cur" {
				meta["hotspotX"] = e.hotspot.X
				meta["hotspotY"] = e.hotspot.Y
			}
			return &picsetgo.Image{Image: pixels, Format: format, Meta: meta}, nil
		}}
	}
	return entries, nil
}
