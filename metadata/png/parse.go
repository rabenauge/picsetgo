package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"strconv"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/hdr"
)

const signature = "\x89PNG\r\n\x1a\n"

type metadataBlock struct {
	start, end, inflated int
	field                metadata.Field
	value                string
}

type document struct {
	apng
	colors                  metadata.ColorMetadata
	hdr                     metadata.HDRMetadata
	iccStart, iccEnd        int
	tech                    metadata.TechnicalMetadata
	hasGamma, srgb, profile bool
	width, height           int
	color, depth            byte
	blocks                  []metadataBlock
	packets                 []photoPacket
}

func parse(ctx context.Context, data []byte, readValues bool) (*document, error) {
	if len(data) < 8 || string(data[:8]) != signature {
		return nil, errors.New("png: invalid signature")
	}
	var doc document
	var hasLight, palette, hasIDAT, endedIDAT, hasPhysical bool
	var exifSize int
	var stored, inflated, imageBytes, textCount int
	for pos := 8; pos < len(data); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(data)-pos < 12 {
			return nil, errors.New("png: truncated chunk")
		}
		size := binary.BigEndian.Uint32(data[pos:])
		if size > uint32(len(data)-pos-12) {
			return nil, errors.New("png: invalid chunk length")
		}
		end := pos + int(size) + 12
		kind := string(data[pos+4 : pos+8])
		for i := range len(kind) {
			c := kind[i]
			if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
				return nil, fmt.Errorf("png: invalid chunk type %q", kind)
			}
		}
		crcData := data[pos+4 : end-4]
		var crc uint32
		for len(crcData) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			n := min(len(crcData), 64<<10)
			crc = crc32.Update(crc, crc32.IEEETable, crcData[:n])
			crcData = crcData[n:]
		}
		if crc != binary.BigEndian.Uint32(data[end-4:]) {
			return nil, fmt.Errorf("png: %s CRC mismatch", kind)
		}
		payload := data[pos+8 : end-4]
		if pos == 8 && kind != "IHDR" {
			return nil, errors.New("png: missing initial IHDR")
		}
		if kind != "IDAT" && hasIDAT {
			endedIDAT = true
		}
		switch kind {
		case "IHDR":
			if pos != 8 || len(payload) != 13 {
				return nil, errors.New("png: invalid IHDR")
			}
			w, h := binary.BigEndian.Uint32(payload), binary.BigEndian.Uint32(payload[4:])
			if w == 0 || h == 0 || w > math.MaxInt32 || h > math.MaxInt32 {
				return nil, errors.New("png: invalid dimensions")
			}
			doc.width, doc.height = int(w), int(h)
			doc.depth, doc.color = payload[8], payload[9]
			if !validDepth(doc.color, doc.depth) || payload[10] != 0 || payload[11] != 0 || payload[12] > 1 {
				return nil, errors.New("png: invalid IHDR parameters")
			}
			doc.tech = metadata.TechnicalMetadata{FileSize: int64(len(data)), Compression: "DEFLATE", Lossless: new(true), ByteOrder: "big", Interlaced: new(payload[12] == 1), HasAlpha: new(doc.color == 4 || doc.color == 6)}
			if *doc.tech.HasAlpha {
				doc.tech.AlphaMode = "Straight"
			}
			doc.tech.ColorModel = map[byte]string{0: "Gray", 2: "RGB", 3: "Indexed", 4: "GrayAlpha", 6: "RGBA"}[doc.color]
			doc.tech.SetChannels(map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[doc.color], int(doc.depth))
		case "acTL", "fcTL", "fdAT":
			if err := doc.control(kind, data[pos+4:end], hasIDAT); err != nil {
				return nil, err
			}
		case "bKGD":
			doc.background = payload
		case "eXIf":
			exifSize += len(payload)
			if exifSize > maxTextBytes || len(doc.packets) >= maxTextChunks {
				return nil, errors.New("png: EXIF exceeds metadata limits")
			}
			doc.packets = append(doc.packets, photoPacket{start: pos, end: end, standard: "EXIF", data: payload})
		case "gAMA":
			if doc.hasGamma || palette || hasIDAT || len(payload) != 4 {
				return nil, errors.New("png: invalid or misplaced gAMA")
			}
			n := binary.BigEndian.Uint32(payload)
			if n == 0 || n > math.MaxInt32 {
				return nil, errors.New("png: invalid gamma")
			}
			doc.hasGamma = true
			doc.tech.Gamma = new(float64(n) / 100000)
			doc.blocks = append(doc.blocks, metadataBlock{start: pos, end: end, field: metadata.Gamma, value: strconv.FormatFloat(*doc.tech.Gamma, 'f', -1, 64)})
		case "sRGB":
			if doc.srgb || len(payload) != 1 || payload[0] > 3 || hasIDAT || palette {
				return nil, errors.New("png: invalid or misplaced sRGB")
			}
			doc.srgb = true
			doc.colors.RenderingIntent = new(uint32(payload[0]))
			doc.tech.ColorSpace = 1
		case "mDCV", "cLLI":
			if hasIDAT || palette || kind == "cLLI" && hasLight {
				return nil, fmt.Errorf("png: duplicate or misplaced %s", kind)
			}
			if kind == "cLLI" {
				hasLight = true
			}
			if err := hdr.Read(&doc.hdr, kind, payload); err != nil {
				return nil, fmt.Errorf("png: %w", err)
			}
		case "iCCP":
			if doc.iccStart != 0 || palette || hasIDAT || len(payload) > metadata.MaxICCSize+65536 {
				return nil, errors.New("png: invalid or misplaced iCCP")
			}
			doc.profile = true
			doc.iccStart, doc.iccEnd = pos, end
			if readValues {
				name, z, ok := bytes.Cut(payload, []byte{0})
				if !ok || !validKeyword(name) || len(z) < 2 || z[0] != 0 {
					return nil, errors.New("png: invalid iCCP header")
				}
				profile, err := inflateText(z[1:], metadata.MaxICCSize)
				if err != nil {
					return nil, fmt.Errorf("png: iCCP: %w", err)
				}
				doc.colors.ICCProfile = profile
				var label []rune
				for _, v := range name {
					label = append(label, rune(v))
				}
				doc.colors.ICCProfileName = string(label)
			}
		case "cICP":
			if doc.colors.CICP != nil || len(payload) != 4 || payload[2] != 0 || payload[3] > 1 || palette || hasIDAT {
				return nil, errors.New("png: invalid or misplaced cICP")
			}
			doc.profile = true
			doc.colors.SetCICP(metadata.CICP{Primaries: uint16(payload[0]), Transfer: uint16(payload[1]), FullRange: payload[3] == 1})
		case "cHRM":
			if len(payload) != 32 || hasIDAT || palette {
				return nil, errors.New("png: invalid or misplaced cHRM")
			}
			if doc.colors.CICP == nil {
				point := func(i int) metadata.Chromaticity {
					return metadata.Chromaticity{X: float64(binary.BigEndian.Uint32(payload[i:])) / 100000, Y: float64(binary.BigEndian.Uint32(payload[i+4:])) / 100000}
				}
				doc.colors.WhitePoint = new(point(0))
				doc.colors.Chromaticities = &metadata.Chromaticities{Red: point(8), Green: point(16), Blue: point(24)}
			}
		case "tRNS":
			if doc.color == 0 || doc.color == 2 || doc.color == 3 {
				doc.tech.HasAlpha = new(true)
			}
		case "pHYs":
			if hasPhysical || hasIDAT || size != 9 || payload[8] > 1 {
				return nil, errors.New("png: invalid pHYs chunk")
			}
			hasPhysical = true
			x, y := binary.BigEndian.Uint32(payload), binary.BigEndian.Uint32(payload[4:])
			if x == 0 || y == 0 {
				return nil, errors.New("png: invalid pHYs dimensions")
			}
			field := metadata.PixelsPerMeter
			if payload[8] == 0 {
				// Densities are inversely proportional to physical pixel dimensions.
				field = metadata.PixelAspectRatio
				x, y = y, x
			}
			doc.blocks = append(doc.blocks, metadataBlock{start: pos, end: end, field: field, value: fmt.Sprintf("%d:%d", x, y)})
		case "PLTE":
			if doc.color == 3 {
				doc.tech.PaletteSize = len(payload) / 3
			}
			if palette || hasIDAT || doc.color == 0 || doc.color == 4 || size == 0 || size > 768 || size%3 != 0 || (doc.color == 3 && size/3 > 1<<doc.depth) {
				return nil, errors.New("png: invalid PLTE")
			}
			doc.palette = payload
			palette = true
		case "IDAT":
			if endedIDAT || (doc.color == 3 && !palette) {
				return nil, errors.New("png: invalid IDAT order")
			}
			hasIDAT = true
			imageBytes += len(payload)
		case "IEND":
			if imageBytes == 0 || size != 0 || end != len(data) {
				return nil, errors.New("png: invalid IEND or trailing data")
			}
			if doc.actl != nil && (len(doc.frames) != int(binary.BigEndian.Uint32(doc.actl[4:])) || !doc.frameData) {
				return nil, errors.New("png: incomplete APNG frame sequence")
			}
			return &doc, nil
		case "tEXt", "zTXt", "iTXt":
			stored += len(payload)
			textCount++
			if stored > maxTextBytes || textCount > maxTextChunks {
				return nil, errors.New("png: text exceeds metadata limits")
			}
			t, err := readText(kind, payload, maxTextBytes-inflated, readValues)
			if err != nil {
				return nil, fmt.Errorf("png: %s at offset %d: %w", kind, pos, err)
			}
			if key, _, _ := bytes.Cut(payload, []byte{0}); readValues && bytes.EqualFold(key, []byte("XML:com.adobe.xmp")) {
				doc.packets = append(doc.packets, photoPacket{start: pos, end: end, blockIndex: len(doc.blocks), standard: "XMP", data: []byte(t.value)})
			}
			inflated += t.inflated
			t.start, t.end = pos, end
			doc.blocks = append(doc.blocks, t)
		default:
			if kind[0] < 'a' {
				return nil, fmt.Errorf("png: unknown critical chunk %q", kind)
			}
		}
		pos = end
	}
	return nil, errors.New("png: missing IEND")
}

func validDepth(color, depth byte) bool {
	switch color {
	case 0:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8 || depth == 16
	case 2, 4, 6:
		return depth == 8 || depth == 16
	case 3:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8
	default:
		return false
	}
}
