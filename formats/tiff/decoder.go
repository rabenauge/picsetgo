// Package tiff registers a TIFF and BigTIFF decoder and a classic TIFF encoder.
// [Encoder] writes the primary image with lossless Deflate compression by
// default. Use [github.com/rabenauge/picsetgo/metadata/tiff] to inspect or
// edit an existing TIFF or BigTIFF page without decoding pixels.
package tiff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"sort"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bigtiff"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/previewcodec/tiffcodec"
	stdtiff "golang.org/x/image/tiff"
)

type Decoder struct{}

var errNotTIFF = errors.New("not a TIFF image")

func init() { picsetgo.Register(Decoder{}) }

// AllowsSpecialization permits a positively identified RAW subtype to claim a shared TIFF header.
func (Decoder) AllowsSpecialization() bool { return true }

func (Decoder) Format() string { return "tiff" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "tiff",
		Description: "TIFF or BigTIFF image (first page)",
		Extensions:  []string{".tif", ".tiff", ".btf", ".tf8", ".btiff"},
		MimeTypes:   []string{"image/tiff"},
	}
}

func (Decoder) Match(data []byte) bool {
	return bigtiff.Match(data) || len(data) >= 4 && (string(data[:4]) == "II\x2a\x00" || string(data[:4]) == "MM\x00\x2a")
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errNotTIFF
	}
	if bigtiff.Match(data) {
		return d.decodeBigTIFF(bytes.NewReader(data), int64(len(data)))
	}
	data, warnings := repairTIFFDirectory(data)
	img, err := d.decodeImage(bytes.NewReader(data), picsetgo.DecodeLimits{})
	if err == nil {
		img.Warnings = warnings
	}
	return img, err
}

func (d Decoder) decodeImage(r interface {
	io.Reader
	io.ReaderAt
}, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	config, err := tiffcodec.Config(r)
	if err != nil {
		return nil, err
	}
	if _, err := l.RasterBytes(config); err != nil {
		return nil, err
	}
	img, err := packedStrip(r, config)
	if img == nil && err == nil {
		img, err = stdtiff.Decode(r)
	}
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta:   map[string]any{"width": config.Width, "height": config.Height},
	}, nil
}

// repairTIFFDirectory handles two classic TIFF variants emitted by older
// scanners: an unsorted first IFD and an omitted byte count for one raw strip.
// It leaves the input untouched and lets the standard decoder reject any
// directory that cannot be repaired without guessing raster layout.
func repairTIFFDirectory(data []byte) ([]byte, []string) {
	if len(data) < 8 {
		return data, nil
	}
	order, offset := firstTIFFDirectory(data[:8])
	if offset > int64(len(data)) {
		return data, nil
	}
	directory, warnings := replacementTIFFDirectory(data[offset:], order, uint64(len(data)))
	if directory == nil {
		return data, nil
	}
	repaired := make([]byte, len(data)+len(directory))
	copy(repaired, data)
	copy(repaired[len(data):], directory)
	order.PutUint32(repaired[4:8], uint32(len(data)))
	return repaired, warnings
}

func firstTIFFDirectory(header []byte) (binary.ByteOrder, int64) {
	var order binary.ByteOrder = binary.LittleEndian
	if header[0] == 'M' {
		order = binary.BigEndian
	}
	return order, int64(order.Uint32(header[4:8]))
}

func replacementTIFFDirectory(directory []byte, order binary.ByteOrder, fileSize uint64) ([]byte, []string) {
	const entrySize = 12
	const countSize, nextOffsetSize = 2, 4
	if len(directory) < countSize+nextOffsetSize {
		return nil, nil
	}
	count := int(order.Uint16(directory[:countSize]))
	if count > (len(directory)-countSize-nextOffsetSize)/entrySize {
		return nil, nil
	}
	end := countSize + count*entrySize
	// Most classic TIFFs have a sorted IFD and explicit strip byte counts.
	// Avoid building the repair map and replacement entries for those files.
	sorted, hasStripCountsOrTiles := true, false
	var last uint16
	for i := countSize; i < end; i += entrySize {
		tag := order.Uint16(directory[i:])
		if i != countSize && tag <= last {
			sorted = false
			break
		}
		hasStripCountsOrTiles = hasStripCountsOrTiles || tag == 279 || tag == 324 || tag == 325
		last = tag
	}
	if sorted && hasStripCountsOrTiles {
		return nil, nil
	}
	entries := make([][]byte, 0, count+1)
	tags := make(map[uint16][]byte, count)
	for i := 0; i < count; i++ {
		start := countSize + i*entrySize
		entry := directory[start : start+entrySize]
		tag := order.Uint16(entry[:2])
		if _, exists := tags[tag]; exists {
			return nil, nil
		}
		tags[tag] = entry
		entries = append(entries, entry)
	}
	var warnings []string
	if !sorted {
		warnings = append(warnings, "TIFF tags in the first image directory are out of order; sorted them before decoding")
	}
	if _, hasCount := tags[279]; !hasCount {
		if stripBytes, ok := missingRawStripByteCount(fileSize, order, tags); ok && len(entries) < int(^uint16(0)) {
			var entry [entrySize]byte
			order.PutUint16(entry[:2], 279)
			order.PutUint16(entry[2:4], 4)
			order.PutUint32(entry[4:8], 1)
			order.PutUint32(entry[8:12], stripBytes)
			entries = append(entries, entry[:])
			warnings = append(warnings, fmt.Sprintf("TIFF StripByteCounts is missing; inferred %d bytes for the uncompressed strip", stripBytes))
		}
	}
	if len(warnings) == 0 || fileSize > uint64(^uint32(0)) {
		return nil, nil
	}
	sort.Slice(entries, func(i, j int) bool { return order.Uint16(entries[i][:2]) < order.Uint16(entries[j][:2]) })
	directorySize := countSize + len(entries)*entrySize + nextOffsetSize
	if uint64(directorySize) > uint64(^uint32(0))-fileSize {
		return nil, nil
	}
	repaired := make([]byte, directorySize)
	order.PutUint16(repaired[:countSize], uint16(len(entries)))
	position := countSize
	for _, entry := range entries {
		copy(repaired[position:position+entrySize], entry)
		position += entrySize
	}
	copy(repaired[position:], directory[end:end+nextOffsetSize])
	return repaired, warnings
}

func missingRawStripByteCount(fileSize uint64, order binary.ByteOrder, tags map[uint16][]byte) (uint32, bool) {
	value := func(tag uint16) (uint32, bool) {
		entry, exists := tags[tag]
		if !exists || order.Uint32(entry[4:8]) != 1 {
			return 0, false
		}
		switch order.Uint16(entry[2:4]) {
		case 3:
			return uint32(order.Uint16(entry[8:10])), true
		case 4:
			return order.Uint32(entry[8:12]), true
		default:
			return 0, false
		}
	}
	compression, ok := value(259)
	if !ok || compression != 1 || tags[324] != nil || tags[325] != nil {
		return 0, false
	}
	if _, exists := tags[284]; exists {
		setting, ok := value(284)
		if !ok || setting != 1 {
			return 0, false
		}
	}
	width, widthOK := value(256)
	height, heightOK := value(257)
	bits, bitsOK := value(258)
	samples, samplesOK := value(277)
	stripOffset, offsetOK := value(273)
	if !widthOK || !heightOK || !bitsOK || !samplesOK || !offsetOK ||
		width == 0 || height == 0 || bits == 0 || bits > 16 || samples == 0 || samples > 4 {
		return 0, false
	}
	if _, exists := tags[278]; exists {
		rowsPerStrip, ok := value(278)
		if !ok || rowsPerStrip < height {
			return 0, false
		}
	}
	rowBytes := (uint64(width)*uint64(bits)*uint64(samples) + 7) / 8
	if uint64(stripOffset) > fileSize || rowBytes > (fileSize-uint64(stripOffset))/uint64(height) {
		return 0, false
	}
	size := rowBytes * uint64(height)
	if size == 0 || size > uint64(^uint32(0)) {
		return 0, false
	}
	return uint32(size), true
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if bigtiff.Match(data) {
		return bigConfig(bytes.NewReader(data), int64(len(data)))
	}
	data, _ = repairTIFFDirectory(data)
	return tiffcodec.Config(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	if len(data) < 8 {
		return nil, io.ErrUnexpectedEOF
	}
	if bigtiff.Match(data) {
		return d.bigPages(data)
	}
	order, _ := firstTIFFDirectory(data)
	pages, err := collectionindex.Pages(data, order)
	if err != nil {
		return nil, err
	}
	entries := make([]picsetgo.CollectionEntry, len(pages))
	for i, r := range pages {
		var width, height, orientation int
		for tags := r.Tags; len(tags) > 0; tags = tags[12:] {
			tag := order.Uint16(tags)
			if tag == 274 && order.Uint16(tags[2:]) == 3 && order.Uint32(tags[4:]) == 1 {
				if v := order.Uint16(tags[8:]); v >= 1 && v <= 8 {
					orientation = int(v)
				}
			}
			if (tag != 256 && tag != 257) || order.Uint32(tags[4:]) != 1 {
				continue
			}
			var n int
			switch order.Uint16(tags[2:]) {
			case 3:
				n = int(order.Uint16(tags[8:]))
			case 4:
				n = int(order.Uint32(tags[8:]))
			}
			if tag == 256 {
				width = n
			} else {
				height = n
			}
		}
		if width <= 0 || height <= 0 {
			return nil, fmt.Errorf("TIFF page %d: invalid dimensions", i)
		}
		entries[i] = picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPage, Orientation: orientation, SourceIndex: i, Width: width, Height: height}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			section := func() *io.SectionReader { return io.NewSectionReader(r, 0, int64(len(data))) }
			cfg, err := tiffcodec.Config(section())
			if err != nil && hasTIFFDirectoryRepair(section()) {
				// A legacy TIFF repair may need a contiguous input.
				b, readErr := io.ReadAll(section())
				if readErr != nil {
					return nil, readErr
				}
				cfg, err = d.ImageConfig(b)
				if err != nil {
					return nil, err
				}
				if _, err := l.RasterBytes(cfg); err != nil {
					return nil, err
				}
				return d.Decode(b)
			}
			if err != nil {
				return nil, fmt.Errorf("TIFF page %d: %w", i, err)
			}
			if _, err := l.RasterBytes(cfg); err != nil {
				return nil, err
			}
			img, _, err := d.DecodeReaderAt(r, int64(len(data)))
			return img, err
		}}
	}
	return entries, nil
}
