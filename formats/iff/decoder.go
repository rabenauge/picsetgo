package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/iffdata"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}
type PBMDecoder struct{}
type ACBMDecoder struct{}
type ANIMDecoder struct{}

var decoders = [...]picsetgo.Decoder{
	Decoder{}, PBMDecoder{}, ACBMDecoder{}, ANIMDecoder{},
	RGB8Decoder{}, RGBNDecoder{}, DEEPDecoder{},
}

func init() {
	for _, d := range decoders {
		picsetgo.Register(d)
	}
}

func (Decoder) Format() string     { return "ilbm" }
func (PBMDecoder) Format() string  { return "pbm" }
func (ACBMDecoder) Format() string { return "acbm" }
func (ANIMDecoder) Format() string { return "anim" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(true), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (PBMDecoder) DecoderFeatures() picsetgo.DecoderFeatures  { return (Decoder{}).DecoderFeatures() }
func (ACBMDecoder) DecoderFeatures() picsetgo.DecoderFeatures { return (Decoder{}).DecoderFeatures() }
func (ANIMDecoder) DecoderFeatures() picsetgo.DecoderFeatures { return (Decoder{}).DecoderFeatures() }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "ilbm",
		Description: "Amiga IFF ILBM bitplane image",
		Extensions:  []string{".iff", ".ilbm", ".lbm"},
	}
}

func (PBMDecoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "pbm",
		Description: "Amiga IFF PBM 8-bit chunky paletted image",
		Extensions:  []string{".iff", ".pbm", ".lbm"},
	}
}

func (ACBMDecoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "acbm",
		Description: "Amiga IFF ACBM contiguous bitplane image",
		Extensions:  []string{".iff", ".acbm"},
	}
}

func (ANIMDecoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "anim",
		Description: "Amiga IFF ANIM animation",
		Extensions:  []string{".anim", ".iff"},
	}
}

func (Decoder) Match(data []byte) bool {
	return matchFormType(data, "ILBM")
}

func (PBMDecoder) Match(data []byte) bool { return matchFormType(data, "PBM ") }
func (ACBMDecoder) Match(data []byte) bool {
	return matchFormType(data, "ACBM")
}
func (ANIMDecoder) Match(data []byte) bool { return matchFormType(data, "ANIM") }

type bmhd struct {
	W, H         uint16
	X, Y         int16
	NPlanes      uint8
	Masking      uint8
	Compression  uint8
	Pad1         uint8
	Transparent  uint16
	XAspect      uint8
	YAspect      uint8
	PageW, PageH int16
}

type parsed struct {
	limits         picsetgo.DecodeLimits
	still          bool
	indexedChunks  indexedChunkInfo
	lineColors     *paletteChanges
	lineChunks     scanlineChunks
	formType       string
	head           bmhd
	deep           *iffdata.Deep
	cmap           color.Palette
	body           []byte
	annotations    []string
	textProperties map[string]string
	grab           *image.Point
	bitmapChunkID  string
	colorRanges    []colorRange
	cycleChunks    []planar.Chunk
	camg           uint32
	warnings       []string
}

type colorRange struct {
	iffdata.Cycle
	period cyclePeriod
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, limits, false)
}

func (d Decoder) Preview(_ context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, o.Limits(), true)
}

func (d PBMDecoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d PBMDecoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, limits, false)
}

func (d PBMDecoder) Preview(_ context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, o.Limits(), true)
}

func (d ACBMDecoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d ACBMDecoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, limits, false)
}

func (d ACBMDecoder) Preview(_ context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return decodeIFFBitmap(data, d.Format(), d.Match, o.Limits(), true)
}

func decodeIFFBitmap(data []byte, format string, match func([]byte) bool, limits picsetgo.DecodeLimits, still bool) (*picsetgo.Image, error) {
	if !match(data) {
		return nil, fmt.Errorf("not an IFF %s FORM", format)
	}
	p, err := parse(data)
	if err != nil {
		return nil, err
	}
	p.limits, p.still = limits, still
	if still {
		p.colorRanges, p.cycleChunks = nil, nil
	}
	if p.formType == "PBM " {
		return decodePBM(p, format)
	}
	if p.formType == "ACBM" {
		return decodeACBM(p, format)
	}
	if p.head.Compression == 1 {
		layout, err := p.planarLayout()
		if err != nil {
			return nil, err
		}
		return decodeByteRunILBM(p, format, layout)
	}

	body, rowBytes, rowStride, planes, err := preparePlanarBody(p)
	if err != nil {
		return nil, err
	}

	return renderPlanar(p, format, body, rowBytes, rowStride, planes)
}

type planarLayout struct {
	rowBytes, stride, planes, maskPlanes, size int
}

func (p *parsed) planarLayout() (planarLayout, error) {
	if err := imagelimit.Dimensions(int(p.head.W), int(p.head.H)); err != nil {
		return planarLayout{}, err
	}
	if p.head.NPlanes == 0 || (p.head.NPlanes > 8 && p.head.NPlanes != 24) {
		return planarLayout{}, fmt.Errorf("unsupported IFF bitplane count %d; currently supports 1..8 or 24 bitplanes", p.head.NPlanes)
	}
	maskPlanes, err := maskPlaneCount(p.head.Masking)
	if err != nil {
		return planarLayout{}, err
	}
	if len(p.cmap) == 0 && p.head.NPlanes <= 8 {
		p.cmap = defaultPalette(1 << p.head.NPlanes)
	}

	rowBytes := int(((uint32(p.head.W) + 15) / 16) * 2)
	planes := int(p.head.NPlanes)
	rowStride, err := imagelimit.Bytes(rowBytes, planes+maskPlanes)
	if err != nil {
		return planarLayout{}, fmt.Errorf("invalid ILBM row size: %w", err)
	}
	expected, err := imagelimit.Bytes(rowStride, int(p.head.H))
	if err != nil {
		return planarLayout{}, fmt.Errorf("invalid %s bitmap size: %w", p.formType, err)
	}
	return planarLayout{rowBytes: rowBytes, stride: rowStride, planes: planes, maskPlanes: maskPlanes, size: expected}, nil
}

func preparePlanarBody(p *parsed) ([]byte, int, int, int, error) {
	layout, err := p.planarLayout()
	if err != nil {
		return nil, 0, 0, 0, err
	}
	body := p.body
	if p.head.Compression == 1 {
		rle := byteRun1{encoded: body, expected: layout.size}
		body, err = rle.unpack()
		if err != nil {
			return nil, 0, 0, 0, err
		}
		p.warnings = rle.appendWarnings(p.warnings)
	} else if p.head.Compression == 2 {
		if p.formType != "ILBM" {
			return nil, 0, 0, 0, fmt.Errorf("VDAT compression is not supported for IFF %s", p.formType)
		}
		body, err = unpackVDATBody(body, layout.rowBytes, layout.stride, layout.planes+layout.maskPlanes, int(p.head.H))
		if err != nil {
			return nil, 0, 0, 0, err
		}
	} else if p.head.Compression != 0 {
		return nil, 0, 0, 0, fmt.Errorf("unsupported IFF compression %d", p.head.Compression)
	}
	if len(body) < layout.size {
		return nil, 0, 0, 0, fmt.Errorf("%s too short: got %d bytes, need %d", p.bitmapChunkID, len(body), layout.size)
	}
	if extra := len(body) - layout.size; extra > 0 {
		p.warnings = append(p.warnings, fmt.Sprintf("IFF %s contains %d extra bytes after the complete raster; ignored them", p.bitmapChunkID, extra))
	}
	return body, layout.rowBytes, layout.stride, layout.planes, nil
}

// Bitmap renderers request rows once in order and consume them before reading
// the next row.
type bitmapRows func(y int) ([]byte, error)

func storedBitmapRows(body []byte, stride int) bitmapRows {
	return func(y int) ([]byte, error) {
		start := y * stride
		return body[start : start+stride], nil
	}
}

func renderPlanar(p *parsed, format string, body []byte, rowBytes, rowStride, planes int) (*picsetgo.Image, error) {
	return renderPlanarRows(p, format, rowBytes, planes, storedBitmapRows(body, rowStride))
}

func renderPlanarRows(p *parsed, format string, rowBytes, planes int, readRow bitmapRows) (*picsetgo.Image, error) {
	mode := "paletted"
	var out image.Image
	var indexed *image.Paletted
	var scanlines *scanlineBitmap
	var ham *hamRaster
	var frames []picsetgo.AnimationFrame
	var active []colorRange
	var retainIndexed bool
	var err error
	switch {
	case planes == 24:
		mode = "truecolor-24"
		out, err = renderTrueColor24(p, rowBytes, readRow)
	case p.lineColors != nil:
		if isHAM(p.camg) {
			mode = "ham"
		} else if p.extraHalfBrite() {
			mode = "ehb"
		}
		out, scanlines, frames, err = renderScanlineBitmap(p, rowBytes, readRow)
	case isHAM(p.camg):
		mode = "ham"
		out, ham, frames, err = renderHAM(p, rowBytes, planes, readRow, format != "anim" && !p.still)
	default:
		pal := p.cmap
		if p.extraHalfBrite() {
			mode = "ehb"
			pal = ehbPalette(pal)
		}
		retainIndexed = format != "anim" && !p.still
		if format != "anim" && mode == "paletted" {
			pal = completeIndexedPalette(pal, planes)
		}
		indexed, active, err = indexedRaster(p, pal, retainIndexed)
		if err != nil {
			return nil, err
		}
		out, err = renderPaletted(p, pal, indexed, rowBytes, planes, readRow)
	}
	if err != nil {
		return nil, err
	}

	img := &picsetgo.Image{
		Image:    out,
		Format:   format,
		Warnings: p.warnings,
		Meta: map[string]any{
			"width":       int(p.head.W),
			"height":      int(p.head.H),
			"planes":      int(p.head.NPlanes),
			"compression": int(p.head.Compression),
			"masking":     int(p.head.Masking),
			"camg":        p.camg,
			"mode":        mode,
		},
	}
	p.addBitmapMetadata(img.Meta)
	if scanlines != nil {
		img.Meta["paletteChangeLines"] = len(p.lineColors.Lines)
		img.Hardware = scanlines
		img.Frames = frames
		if len(p.colorRanges) > 0 {
			img.Meta["colorCycles"] = colorCycleMeta(p.colorRanges)
		}
	} else if ham != nil {
		img.Frames = frames
		if len(p.colorRanges) > 0 {
			img.Meta["colorCycles"] = colorCycleMeta(p.colorRanges)
		}
		attachHAMSource(img, p, ham)
	} else if retainIndexed || len(p.cycleChunks) > 0 {
		err = attachIndexedSource(img, p, indexed, active)
		if err != nil {
			return nil, err
		}
	}
	if planes == 24 {
		source := &trueColorSource{head: p.head}
		if p.indexedChunks.hasCAMG {
			source.camg = binary.BigEndian.AppendUint32(nil, p.camg)
		}
		img.Hardware = source
	}
	return img, nil
}

func decodeACBM(p *parsed, format string) (*picsetgo.Image, error) {
	body, rowBytes, rowStride, planes, err := preparePlanarBody(p)
	if err != nil {
		return nil, err
	}
	planeSize := rowBytes * int(p.head.H)
	totalPlanes := rowStride / rowBytes
	row := make([]byte, rowStride)
	return renderPlanarRows(p, format, rowBytes, planes, func(y int) ([]byte, error) {
		for plane := 0; plane < totalPlanes; plane++ {
			src := plane*planeSize + y*rowBytes
			dst := plane * rowBytes
			copy(row[dst:dst+rowBytes], body[src:src+rowBytes])
		}
		return row, nil
	})
}

func colorCycleMeta(ranges []colorRange) []map[string]any {
	out := make([]map[string]any, 0, len(ranges))
	for _, r := range ranges {
		entry := map[string]any{
			"low":     int(r.Low),
			"high":    int(r.High),
			"active":  r.Active,
			"reverse": r.Reverse,
		}
		if r.CCRT != nil {
			entry["chunk"] = "CCRT"
			entry["direction"] = int(r.CCRT.Direction)
			entry["seconds"] = int(r.CCRT.Seconds)
			entry["microseconds"] = int(r.CCRT.Microseconds)
		} else {
			entry["rate"] = int(r.Rate)
			entry["flags"] = int(r.Flags)
			if d := r.DRNG; d != nil {
				entry["chunk"] = "DRNG"
				entry["ntrue"] = len(d.Colors)
				entry["nregs"] = len(d.Registers)
			}
		}
		out = append(out, entry)
	}
	return out
}

// Masked images need their original indices for both playback and native export.
func indexedRaster(p *parsed, pal color.Palette, retainIndexed bool) (*image.Paletted, []colorRange, error) {
	registers := len(p.cmap)
	if p.extraHalfBrite() {
		registers = 32
	}
	active := activeColorRanges(p.colorRanges, registers)
	if hasAlpha(p) && !retainIndexed && len(p.cycleChunks) == 0 {
		return nil, nil, nil
	}
	// Check the source and all snapshots before allocating even the index map.
	// A masked source retains its original indices alongside the RGBA view.
	count := 1
	if len(active) > 0 {
		count += len(cycleFrameDelays(active))
	}
	pixels := int64(p.head.W) * int64(p.head.H)
	required := int64(count) * pixels
	if hasAlpha(p) {
		required = 4*required + pixels
	}
	if err := p.limits.CheckBytes(required); err != nil {
		return nil, nil, err
	}
	return image.NewPaletted(image.Rect(0, 0, int(p.head.W), int(p.head.H)), pal), active, nil
}

func colorCycleFrames(indexed *image.Paletted, base image.Image, active []colorRange, ehb bool) ([]picsetgo.AnimationFrame, error) {
	if len(active) == 0 {
		return nil, nil
	}
	delays := cycleFrameDelays(active)
	// Include the source raster and every independently editable snapshot.
	// Use the same conservative palette-entry size as the IFF config reader.
	paletteBytes := 24 * int64(len(indexed.Palette))
	sourceBytes := int64(len(indexed.Pix)) + paletteBytes
	frameBytes := sourceBytes
	masked, _ := base.(*image.NRGBA)
	if masked != nil {
		sourceBytes += int64(len(masked.Pix))
		frameBytes = int64(len(masked.Pix)) + paletteBytes
	}
	if sourceBytes+int64(len(delays))*frameBytes > imagelimit.MaxBytes {
		return nil, errors.New("IFF color cycle frames exceed decoded byte limit")
	}
	frames := make([]picsetgo.AnimationFrame, 0, len(delays))
	t := 0
	for _, delay := range delays {
		pal := cyclePaletteAt(indexed.Palette, active, t)
		if ehb {
			updateHalfBriteColors(pal)
		}
		var frame image.Image
		if masked != nil {
			frame = maskedCycleFrame(indexed, pal, masked)
		} else {
			snapshot := *indexed
			snapshot.Pix = bytes.Clone(indexed.Pix)
			snapshot.Palette = pal
			frame = &snapshot
		}
		frames = append(frames, picsetgo.AnimationFrame{Image: frame, Delay: delay})
		t += delay
	}
	return frames, nil
}

func cyclePaletteAt(base color.Palette, active []colorRange, t int) color.Palette {
	pal := append(color.Palette(nil), base...)
	for _, r := range active {
		applyColorCycleStep(pal, r, r.period.stepAt(int64(t)))
	}
	return pal
}

// Both rasters cover the complete bitmap. Cycle RGB by the original color
// index and keep alpha at its original pixel position.
func maskedCycleFrame(indexed *image.Paletted, pal color.Palette, base *image.NRGBA) *image.NRGBA {
	frame := image.NewNRGBA(base.Rect)
	for i, index := range indexed.Pix {
		c := nrgbaAt(pal, int(index))
		offset := 4 * i
		frame.Pix[offset] = c.R
		frame.Pix[offset+1] = c.G
		frame.Pix[offset+2] = c.B
		frame.Pix[offset+3] = base.Pix[offset+3]
	}
	return frame
}

func activeColorRanges(ranges []colorRange, paletteLen int) []colorRange {
	// Graphicraft and Deluxe Paint descriptors may coexist for compatibility.
	// Suppress matching legacy rates during playback while retaining both chunks.
	type crngKey struct {
		low, high byte
		reverse   bool
		rate      int64
	}
	var ccrtRates map[crngKey]bool
	for _, r := range ranges {
		if r.Active && r.CCRT != nil {
			if ccrtRates == nil {
				ccrtRates = make(map[crngKey]bool)
			}
			micros := r.CCRT.IntervalMicros()
			rate := (16384*1_000_000 + 30*micros) / (60 * micros)
			ccrtRates[crngKey{r.Low, r.High, r.Reverse, rate}] = true
		}
	}
	out := make([]colorRange, 0, len(ranges))
	for _, r := range ranges {
		if !r.Active || r.High <= r.Low {
			continue
		}
		if r.DRNG != nil {
			if int(r.DRNG.MaxRegister) >= paletteLen {
				continue
			}
		} else if int(r.High) >= paletteLen || r.CCRT == nil && ccrtRates[crngKey{r.Low, r.High, r.Reverse, int64(r.Rate)}] {
			continue
		}
		r.period = r.period.reduced()
		out = append(out, r)
	}
	// At a single rate show every step, even if the change is faster
	// than the minimum GIF display interval. Mixed rates use wall time.
	if len(out) != 0 && out[0].period.num < 2*out[0].period.den {
		for _, r := range out[1:] {
			if r.period != out[0].period {
				return out
			}
		}
		for i := range out {
			out[i].period = cyclePeriod{2, 1}
		}
	}
	return out
}

func applyColorCycleStep(pal color.Palette, r colorRange, step int64) {
	low := int(r.Low)
	high := int(r.High)
	n := high - low + 1
	if n <= 1 {
		return
	}
	offset := int(step % int64(n))
	if offset == 0 {
		return
	}
	if !r.Reverse {
		offset = n - offset
	}
	if r.DRNG != nil {
		applyDiscreteRange(r.DRNG, pal, low, n, offset)
		return
	}
	base := append(color.Palette(nil), pal[low:high+1]...)
	for i := range n {
		pal[low+i] = base[(i+offset)%n]
	}
}

func decodePBM(p *parsed, format string) (*picsetgo.Image, error) {
	if err := imagelimit.Dimensions(int(p.head.W), int(p.head.H)); err != nil {
		return nil, err
	}
	if p.head.NPlanes != 8 {
		return nil, fmt.Errorf("unsupported PBM bit depth %d; currently supports 8-bit chunky PBM", p.head.NPlanes)
	}
	if _, err := maskPlaneCount(p.head.Masking); err != nil {
		return nil, err
	}
	if len(p.cmap) < 256 {
		pal := defaultPalette(256)
		copy(pal, p.cmap)
		p.cmap = pal
	}

	rowBytes := int(p.head.W)
	if rowBytes%2 == 1 {
		rowBytes++
	}
	maskRowBytes := 0
	if p.head.Masking == maskHasMask {
		maskRowBytes = int(((uint32(p.head.W) + 15) / 16) * 2)
	}
	rowStride, err := imagelimit.Sum(rowBytes, maskRowBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid PBM row size: %w", err)
	}
	expected, err := imagelimit.Bytes(rowStride, int(p.head.H))
	if err != nil {
		return nil, fmt.Errorf("invalid PBM BODY size: %w", err)
	}
	width, height := int(p.head.W), int(p.head.H)
	alpha := hasAlpha(p)
	direct := p.head.Compression == 1 && !alpha && rowStride == width
	var readRow bitmapRows
	rle := byteRun1{encoded: p.body, expected: expected}
	switch p.head.Compression {
	case 1:
		if err := rle.checkLength(); err != nil {
			return nil, err
		}
		if !direct {
			readRow = rle.rows(rowStride)
		}
	case 0:
		if len(p.body) < expected {
			return nil, fmt.Errorf("BODY too short: got %d bytes, need %d", len(p.body), expected)
		}
		readRow = storedBitmapRows(p.body, rowStride)
	default:
		return nil, fmt.Errorf("unsupported PBM compression %d", p.head.Compression)
	}

	var img image.Image
	indexed, active, err := indexedRaster(p, p.cmap, !p.still)
	if err != nil {
		return nil, err
	}
	rect := image.Rect(0, 0, width, height)
	if alpha {
		rgba := image.NewNRGBA(rect)
		for y := range height {
			row, err := readRow(y)
			if err != nil {
				return nil, err
			}
			if indexed != nil {
				copy(indexed.Pix[y*indexed.Stride:][:width], row)
			}
			for x := range width {
				idx := int(row[x])
				c := nrgbaAt(p.cmap, idx)
				c.A = alphaForPixel(p, row, 0, rowBytes, maskRowBytes, x, idx)
				rgba.SetNRGBA(x, y, c)
			}
		}
		img = rgba
	} else {
		if direct {
			if err := rle.expand(indexed.Pix, len(indexed.Pix)); err != nil {
				return nil, err
			}
		} else {
			for y := range height {
				row, err := readRow(y)
				if err != nil {
					return nil, err
				}
				copy(indexed.Pix[y*indexed.Stride:][:width], row)
			}
		}
		img = indexed
	}

	if p.head.Compression == 1 {
		p.warnings = rle.appendWarnings(p.warnings)
	} else if extra := len(p.body) - expected; extra > 0 {
		p.warnings = append(p.warnings, fmt.Sprintf("IFF BODY contains %d extra bytes after the complete raster; ignored them", extra))
	}
	out := &picsetgo.Image{
		Image:    img,
		Format:   format,
		Warnings: p.warnings,
		Meta: map[string]any{
			"width":       int(p.head.W),
			"height":      int(p.head.H),
			"planes":      int(p.head.NPlanes),
			"compression": int(p.head.Compression),
			"masking":     int(p.head.Masking),
			"camg":        p.camg,
			"mode":        "chunky-paletted",
		},
	}
	p.addBitmapMetadata(out.Meta)
	if err := attachIndexedSource(out, p, indexed, active); err != nil {
		return nil, err
	}
	return out, nil
}

func matchFormType(data []byte, formType string) bool {
	return len(data) >= 12 && string(data[0:4]) == "FORM" && string(data[8:12]) == formType
}

func parse(data []byte) (*parsed, error) {
	return parseBitmap(data, true, false)
}

func parseBitmap(data []byte, allowWrapper, allowInitialDelta bool) (*parsed, error) {
	if len(data) < 12 || string(data[0:4]) != "FORM" {
		return nil, errors.New("not an IFF FORM")
	}
	formSize := binary.BigEndian.Uint32(data[4:8])
	if formSize < 4 {
		return nil, errors.New("invalid IFF FORM size")
	}
	// ADPro RGB8 files may count the FORM type twice. The final BODY
	// must still fit exactly within the real file.
	adpro := matchFormType(data, "RGB8") && uint64(formSize)+4 == uint64(len(data))
	if adpro {
		formSize -= 4
	}
	if uint64(formSize)+8 > uint64(len(data)) {
		return nil, errors.New("IFF FORM is truncated")
	}
	formType := string(data[8:12])
	if formType != "ILBM" && formType != "PBM " && formType != "ACBM" && !isDirect(formType) {
		return nil, fmt.Errorf("unsupported IFF bitmap FORM %q", formType)
	}
	p := &parsed{formType: formType}
	if formType == "DEEP" {
		p.deep = new(iffdata.Deep)
	}
	var nested []byte
	var nestedCount, nestedAnnotationIndex int
	var hasBMHD bool
	chunks := data[12 : 8+int(formSize)]
	for len(chunks) >= 8 {
		packet := chunks
		id := chunks[:4]
		size := binary.BigEndian.Uint32(chunks[4:8])
		chunks = chunks[8:]
		if uint32(len(chunks)) < size {
			return nil, fmt.Errorf("chunk %s truncated", id)
		}
		if size > imagelimit.MaxBytes {
			return nil, fmt.Errorf("chunk %s too large: %d bytes", id, size)
		}
		chunk := chunks[:size:size]
		chunks = chunks[size:]
		if size%2 == 1 && len(chunks) > 0 {
			chunks = chunks[1:]
		}

		if isDirect(formType) {
			switch string(id) {
			case "NAME", "AUTH", "(c) ", "ANNO", "GRAB":
				// Share the text and hotspot handling below.
			default:
				if p.deep != nil {
					if err := p.deepChunk(string(id), chunk); err != nil {
						return nil, err
					}
					continue
				}
				if string(id) != "BMHD" && string(id) != "BODY" && string(id) != "CAMG" {
					continue
				}
			}
		}
		switch string(id) {
		case "BMHD":
			if len(chunk) < 20 {
				return nil, errors.New("BMHD too short")
			}
			hasBMHD = true
			p.head.W = binary.BigEndian.Uint16(chunk[0:2])
			p.head.H = binary.BigEndian.Uint16(chunk[2:4])
			p.head.X = int16(binary.BigEndian.Uint16(chunk[4:6]))
			p.head.Y = int16(binary.BigEndian.Uint16(chunk[6:8]))
			p.head.NPlanes = chunk[8]
			p.head.Masking = chunk[9]
			p.head.Compression = chunk[10]
			p.head.Pad1 = chunk[11]
			p.head.Transparent = binary.BigEndian.Uint16(chunk[12:14])
			p.head.XAspect = chunk[14]
			p.head.YAspect = chunk[15]
			p.head.PageW = int16(binary.BigEndian.Uint16(chunk[16:18]))
			p.head.PageH = int16(binary.BigEndian.Uint16(chunk[18:20]))
		case "CMAP":
			if len(chunk)%3 != 0 {
				return nil, errors.New("CMAP size is not divisible by 3")
			}
			p.cmap = paletteFromCMAP(chunk)
			p.indexedChunks.hasCMAP = true
			p.indexedChunks.cmapEntries = len(p.cmap)
		case "BODY":
			if adpro {
				if len(chunks) != 0 {
					return nil, errors.New("IFF FORM is truncated")
				}
				p.warnings = append(p.warnings, "RGB8 FORM size exceeds input by four bytes, using complete final BODY")
			}
			p.body = chunk
			p.bitmapChunkID = "BODY"
		case "DLTA":
			if allowInitialDelta && p.bitmapChunkID == "" {
				p.body = chunk
				p.bitmapChunkID = "DLTA"
			}
		case "ABIT":
			p.body = chunk
			p.bitmapChunkID = "ABIT"
		case "CAMG":
			if len(chunk) >= 4 {
				p.camg = binary.BigEndian.Uint32(chunk[:4])
				p.indexedChunks.hasCAMG = true
			}
		case "GRAB":
			if len(chunk) >= 4 {
				p.grab = &image.Point{
					X: int(int16(binary.BigEndian.Uint16(chunk))),
					Y: int(int16(binary.BigEndian.Uint16(chunk[2:]))),
				}
			}
		case "ANNO":
			// A Go string owns the complete payload, including non-UTF-8 bytes.
			p.annotations = append(p.annotations, string(chunk))
		case "NAME", "AUTH", "(c) ":
			if p.textProperties == nil {
				p.textProperties = make(map[string]string)
			}
			p.textProperties[string(id)] = string(chunk)
		case "PCHG", "SHAM", "CTBL", "DYCP":
			if formType != "PBM " {
				if err := p.lineChunks.add(string(id), chunk); err != nil {
					return nil, err
				}
			}
		case "CRNG", "CCRT", "DRNG":
			chunkID := string(id)
			p.cycleChunks = append(p.cycleChunks, planar.Chunk{ID: chunkID, Data: chunk})
			if cycle, ok := iffdata.ParseCycle(chunkID, chunk); ok {
				ticks, base := cycle.Interval()
				period := cyclePeriod{100 * int64(ticks), int64(base)}
				p.colorRanges = append(p.colorRanges, colorRange{cycle, period})
			}
		case "FORM":
			if allowWrapper && formType == "ILBM" && len(chunk) >= 4 && string(chunk[:4]) == "ILBM" {
				nested = packet[:8+int(size)]
				nestedAnnotationIndex = len(p.annotations)
				nestedCount++
			}
		}
	}
	if len(chunks) != 0 {
		return nil, fmt.Errorf("incomplete IFF chunk header: %d trailing bytes", len(chunks))
	}
	if p.deep != nil {
		if len(p.body) == 0 {
			return nil, errors.New("missing DEEP DBOD")
		}
		return p, nil
	}
	if !hasBMHD && p.bitmapChunkID == "" && nestedCount != 0 {
		if nestedCount > 1 {
			return nil, errMultipleWrappedILBM
		}
		inner, err := parseBitmap(nested, false, false)
		if err != nil {
			return nil, err
		}
		inner.annotations = slices.Insert(p.annotations, nestedAnnotationIndex, inner.annotations...)
		if p.textProperties != nil {
			maps.Copy(p.textProperties, inner.textProperties)
			inner.textProperties = p.textProperties
		}
		inner.warnings = append(inner.warnings, "ILBM outer FORM has no BMHD or BODY; decoded the bitmap from the nested ILBM FORM")
		return inner, nil
	}
	if p.head.W == 0 || p.head.H == 0 {
		return nil, errors.New("missing or invalid BMHD")
	}
	if len(p.lineChunks) > 0 {
		colors, err := p.lineChunks.decode(int(p.head.H))
		if err != nil {
			return nil, err
		}
		p.lineColors = colors
	}
	if len(p.body) == 0 {
		if formType == "ACBM" {
			return nil, errors.New("missing ABIT")
		}
		return nil, errors.New("missing BODY")
	}
	if formType == "ACBM" && p.bitmapChunkID != "ABIT" {
		return nil, errors.New("ACBM requires ABIT chunk")
	}
	return p, nil
}

var errMultipleWrappedILBM = errors.New("ILBM wrapper contains multiple nested ILBM bitmaps")

const (
	camgHAM       = 0x0800
	camgHalfBrite = 0x0080
	camgInterlace = 0x0004

	maskNone             = 0
	maskHasMask          = 1
	maskHasTransparent   = 2
	maskLassoUnsupported = 3
)

func isHAM(camg uint32) bool { return camg&camgHAM != 0 }
func isEHB(camg uint32) bool { return camg&camgHalfBrite != 0 }

func maskPlaneCount(masking uint8) (int, error) {
	switch masking {
	case maskNone, maskHasTransparent:
		return 0, nil
	case maskHasMask:
		return 1, nil
	case maskLassoUnsupported:
		return 0, errors.New("unsupported IFF lasso masking")
	default:
		return 0, fmt.Errorf("unsupported IFF masking mode %d", masking)
	}
}

func hasAlpha(p *parsed) bool {
	return p.head.Masking == maskHasMask || p.head.Masking == maskHasTransparent
}

func renderPaletted(p *parsed, pal color.Palette, indexed *image.Paletted, rowBytes, planes int, readRow bitmapRows) (image.Image, error) {
	if hasAlpha(p) {
		img := image.NewNRGBA(image.Rect(0, 0, int(p.head.W), int(p.head.H)))
		for y := 0; y < int(p.head.H); y++ {
			row, err := readRow(y)
			if err != nil {
				return nil, err
			}
			for x := 0; x < int(p.head.W); x++ {
				idx := pixelBits(row, 0, rowBytes, planes, x)
				if indexed != nil {
					indexed.SetColorIndex(x, y, uint8(idx))
				}
				c := nrgbaAt(pal, idx)
				c.A = alphaForPixel(p, row, 0, planes*rowBytes, rowBytes, x, idx)
				img.SetNRGBA(x, y, c)
			}
		}
		return img, nil
	}

	for y := 0; y < int(p.head.H); y++ {
		row, err := readRow(y)
		if err != nil {
			return nil, err
		}
		dst := indexed.Pix[y*indexed.Stride:][:int(p.head.W)]
		bitplane.DecodeRow(dst, row, rowBytes, planes)
	}
	return indexed, nil
}

func pixelBits(body []byte, rowStart, rowBytes, planes, x int) int {
	idx := 0
	byteOffset := x / 8
	bit := uint(7 - (x % 8))
	for plane := 0; plane < planes; plane++ {
		b := body[rowStart+plane*rowBytes+byteOffset]
		if ((b >> bit) & 1) != 0 {
			idx |= 1 << uint(plane)
		}
	}
	return idx
}

func alphaForPixel(p *parsed, body []byte, rowStart, maskOffset, maskRowBytes, x, idx int) uint8 {
	switch p.head.Masking {
	case maskHasMask:
		if x/8 >= maskRowBytes {
			return 0
		}
		maskStart := rowStart + maskOffset
		maskByte := maskStart + x/8
		if maskRowBytes == 0 || maskByte >= len(body) {
			return 0
		}
		bit := uint(7 - (x % 8))
		if body[maskByte]&(1<<bit) == 0 {
			return 0
		}
	case maskHasTransparent:
		if idx == int(p.head.Transparent) {
			return 0
		}
	}
	return 255
}

func (p *parsed) extraHalfBrite() bool {
	return p.formType != "PBM " && p.head.NPlanes == 6 && isEHB(p.camg) && !isHAM(p.camg)
}

func ehbPalette(src color.Palette) color.Palette {
	pal := make(color.Palette, 64)
	copy(pal, defaultPalette(32))
	copy(pal[:32], src)
	updateHalfBriteColors(pal)
	return pal
}

// The sixth bitplane halves the selected register's current RGB value.
func updateHalfBriteColors(pal color.Palette) {
	for i := range 32 {
		c := rgbaAt(pal, i)
		pal[32+i] = color.RGBA{R: c.R >> 1, G: c.G >> 1, B: c.B >> 1, A: c.A}
	}
}

func hamComponent(v, bits int) uint8 {
	if bits >= 8 {
		return uint8(v & 0xff)
	}
	max := (1 << bits) - 1
	return uint8((v * 255) / max)
}

func rgbaAt(pal color.Palette, i int) color.RGBA {
	if i < 0 || i >= len(pal) {
		return color.RGBA{A: 255}
	}
	r, g, b, a := pal[i].RGBA()
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
}

func nrgbaAt(pal color.Palette, i int) color.NRGBA {
	if i >= 0 && i < len(pal) {
		if c, ok := pal[i].(color.NRGBA); ok {
			return c
		}
	}
	c := rgbaAt(pal, i)
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// A short CMAP may leave some bitplane indices undefined. Give them the
// same opaque black used by the masked renderer for missing registers.
func completeIndexedPalette(pal color.Palette, planes int) color.Palette {
	count := 1 << planes
	if len(pal) >= count {
		return pal
	}
	out := make(color.Palette, count)
	copy(out, pal)
	for i := len(pal); i < count; i++ {
		out[i] = color.RGBA{A: 255}
	}
	return out
}

func defaultPalette(n int) color.Palette {
	if n < 2 {
		n = 2
	}
	pal := make(color.Palette, n)
	for i := range pal {
		v := uint8(0)
		if n > 1 {
			v = uint8((i * 255) / (n - 1))
		}
		pal[i] = color.RGBA{v, v, v, 255}
	}
	return pal
}

func paletteFromCMAP(chunk []byte) color.Palette {
	pal := make(color.Palette, len(chunk)/3)
	for i := range pal {
		j := i * 3
		pal[i] = color.RGBA{R: chunk[j], G: chunk[j+1], B: chunk[j+2], A: 255}
	}
	return pal
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (ACBMDecoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (PBMDecoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (ANIMDecoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }

func (d ACBMDecoder) MatchHeader(data []byte) bool { return d.Match(data) }

func (d PBMDecoder) MatchHeader(data []byte) bool { return d.Match(data) }

func (d ANIMDecoder) MatchHeader(data []byte) bool { return d.Match(data) }
