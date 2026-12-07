package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"math"
	"slices"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Native export needs the original bitplane layout and register numbers,
// including indices hidden by a mask and duplicate colors in different slots.
type sourceBitmap struct {
	indexedChunks *indexedChunkInfo
	indexed       *image.Paletted
	ham           *hamRaster
	head          bmhd
	camg          uint32
	chunks        []planar.Chunk
}

func (*sourceBitmap) SystemName() string     { return "Amiga" }
func (*sourceBitmap) Fields() map[string]any { return nil }
func (s *sourceBitmap) StillMetadata() picsetgo.Metadata {
	if s.ham == nil && s.indexedChunks == nil {
		return nil
	}
	still := *s
	still.chunks = nil
	return &still
}

func attachIndexedSource(img *picsetgo.Image, p *parsed, indexed *image.Paletted, active []colorRange) error {
	if len(p.colorRanges) > 0 {
		img.Meta["colorCycles"] = colorCycleMeta(p.colorRanges)
	}
	frames, err := colorCycleFrames(indexed, img.Image, active, p.extraHalfBrite())
	if err != nil {
		return err
	}
	img.Frames = frames
	if indexed != nil {
		source := newSourceBitmap(p)
		source.indexed = indexed
		chunks := p.indexedChunks
		if p.extraHalfBrite() && chunks.cmapEntries > 32 {
			chunks.ehbExtra = p.cmap[32:]
		}
		source.indexedChunks = &chunks
		img.Hardware = source
	}
	return nil
}

func newSourceBitmap(p *parsed) *sourceBitmap {
	source := &sourceBitmap{head: p.head, camg: p.camg}
	if p.formType == "PBM " {
		// Chunky PBM pixels are always direct palette indices.
		source.camg &^= camgHAM | camgHalfBrite
	}
	for _, chunk := range p.cycleChunks {
		source.chunks = append(source.chunks, planar.Chunk{ID: chunk.ID, Data: bytes.Clone(chunk.Data)})
	}
	return source
}

func attachHAMSource(img *picsetgo.Image, p *parsed, ham *hamRaster) {
	source := newSourceBitmap(p)
	source.ham = ham
	img.Hardware = source
}

func (s *sourceBitmap) encode(w io.Writer, r planar.Raster, opts picsetgo.ILBMEncodeOptions, metadata bitmapExportMetadata) error {
	if opts.Compression != "" && opts.Compression != "none" && opts.Compression != "byterun1" {
		return nativeexport.InvalidOptions("ILBM compression must be none or byterun1")
	}
	r.Preserved = append(slices.Clip(r.Preserved), metadata.chunks...)
	// An explicit display profile uses the normal hardware and depth checks.
	if hasILBMDisplayProfile(opts) {
		if s.ham != nil {
			return nativeexport.InvalidOptions("retaining HAM color cycles requires the original display profile")
		}
		if opts.ModeID == "" && opts.Planes == 0 && !opts.Interlaced && opts.Palette == nil {
			pageHeight := 256
			if opts.VideoStandard == "ntsc" {
				pageHeight = 200
			}
			if r.Width > 320 || r.Height > pageHeight {
				return nativeexport.Invalid("dimensions", "image must fit the selected 320-pixel Lowres page", -1, -1, 0, 0)
			}
		}
		mode := opts.ModeID
		if mode == "" && opts.Hardware == "aga" {
			mode = "aga-indexed"
		}
		if opts.Palette != nil && !slices.Equal(opts.Palette, r.Palette) {
			return nativeexport.InvalidOptions("target palette changes the color-cycle registers")
		}
		r.Planes = opts.Planes
		profile := planar.Profile{ModeID: mode, Hardware: opts.Hardware, VideoStandard: opts.VideoStandard, Interlaced: opts.Interlaced}
		return EncodeIndexedContext(context.Background(), w, r, profile, opts.Compression)
	}

	// Without a target profile, retain the source bitmap geometry and CAMG.
	h := s.head
	h.W, h.H = uint16(r.Width), uint16(r.Height)
	h.XAspect, h.YAspect = metadata.aspect(h.XAspect, h.YAspect)
	h.Compression = 0
	if opts.Compression == "byterun1" {
		h.Compression = 1
	}
	if h.Masking == maskHasTransparent {
		for i, index := range r.Indices {
			if (uint16(index) == h.Transparent) != (r.Mask[i] == 0) {
				h.Masking = maskHasMask
				break
			}
		}
	} else if h.Masking == maskNone && slices.Contains(r.Mask, 0) {
		h.Masking = maskHasMask
	}
	pal := r.Palette
	ehb := s.ham == nil && isEHB(s.camg) && h.NPlanes == 6
	if ehb {
		if len(pal) != 64 {
			return nativeexport.InvalidOptions("EHB requires 32 base and 32 half-bright registers")
		}
		for i, derived := range pal[32:] {
			c := pal[i]
			if derived.R != c.R>>1 || derived.G != c.G>>1 || derived.B != c.B>>1 {
				return nativeexport.InvalidOptions("edited EHB register differs from its half-bright base")
			}
		}
		pal = pal[:32]
	}
	camg := binary.BigEndian.AppendUint32(nil, s.camg)
	if chunks := s.indexedChunks; chunks != nil {
		pal = chunks.storedPalette(pal, int(h.NPlanes), ehb)
		if !chunks.hasCAMG {
			camg = nil
		}
	}
	var cmap []byte
	if pal != nil {
		cmap = make([]byte, 3*len(pal))
	}
	for i, c := range pal {
		cmap[3*i], cmap[3*i+1], cmap[3*i+2] = c.R, c.G, c.B
	}
	header, err := binary.Append(nil, binary.BigEndian, h)
	if err != nil {
		return err
	}
	raster := exportRaster{width: r.Width, height: r.Height, planes: int(h.NPlanes), indices: r.Indices, alpha: r.Mask, hasMask: h.Masking == maskHasMask}
	return writeBitmap(w, header, cmap, camg, func(visit func([]byte) error) error {
		return raster.rows(h.Compression == 1, visit)
	}, r.Preserved...)
}

func (s *sourceBitmap) raster(img image.Image) (planar.Raster, error) {
	b := img.Bounds()
	if b.Dx() > math.MaxUint16 || b.Dy() > math.MaxUint16 {
		return planar.Raster{}, nativeexport.InvalidOptions("image exceeds ILBM bitmap dimensions")
	}
	if err := imagelimit.Dimensions(b.Dx(), b.Dy()); err != nil {
		return planar.Raster{}, err
	}
	resized := b.Dx() != int(s.head.W) || b.Dy() != int(s.head.H)
	r := planar.Raster{Width: b.Dx(), Height: b.Dy(), CAMG: s.camg, TransparentColor: s.head.Transparent, Preserved: s.chunks}
	if s.ham != nil {
		if resized {
			return r, nativeexport.InvalidOptions("source HAM commands do not match image dimensions")
		}
		return s.hamExportRaster(img, r)
	}
	p, paletted := img.(*image.Paletted)
	indexOrigin := b.Min
	if !paletted {
		p = s.indexed
		if resized {
			if !b.In(p.Rect) {
				return r, nativeexport.InvalidOptions("cropped image bounds must lie within the source indices")
			}
		} else {
			indexOrigin = p.Rect.Min
		}
	} else if p == nil || !validPalettedStorage(p) {
		return r, nativeexport.InvalidOptions("incomplete paletted image pixels")
	}
	if len(p.Palette) == 0 || len(p.Palette) > 256 && (s.indexedChunks == nil || len(p.Palette) != s.indexedChunks.cmapEntries) {
		return r, nativeexport.InvalidOptions("invalid number of source palette registers")
	}
	r.Palette = make([]color.NRGBA, len(p.Palette))
	for i, v := range p.Palette {
		c, ok := trueColor8(v)
		if !ok {
			return r, nativeexport.InvalidOptions("invalid source palette entry")
		}
		c.A = 255
		r.Palette[i] = c
	}
	r.Indices = make([]byte, r.Width*r.Height)
	r.Mask = make([]byte, len(r.Indices))
	for y := range r.Height {
		for x := range r.Width {
			pos := y*r.Width + x
			index := p.ColorIndexAt(indexOrigin.X+x, indexOrigin.Y+y)
			if int(index) >= len(r.Palette) || int(index) >= 1<<s.head.NPlanes {
				return r, nativeexport.Invalid("palette-index", "invalid source palette register", x, y, 1, 1)
			}
			c, ok := trueColor8(img.At(b.Min.X+x, b.Min.Y+y))
			if !ok {
				return r, nativeexport.Invalid("color-precision", "indexed ILBM requires 8-bit RGB and binary alpha", x, y, 1, 1)
			}
			r.Mask[pos] = c.A
			c.A = 255
			if !paletted && r.Palette[index] != c {
				// An edited direct-color pixel can move to an existing register.
				n := slices.Index(r.Palette[:min(len(r.Palette), 1<<s.head.NPlanes)], c)
				if n < 0 {
					return r, nativeexport.Invalid("palette-index", "edited pixel is outside the source palette", x, y, 1, 1)
				}
				index = byte(n)
			}
			r.Indices[pos] = index
		}
	}
	return r, nil
}

// Keep source commands where possible, and repair edited scanlines exactly.
func (s *sourceBitmap) hamExportRaster(img image.Image, r planar.Raster) (planar.Raster, error) {
	ham := s.ham
	r.Indices = ham.commands
	r.Mask = make([]byte, len(ham.commands))
	r.Palette = make([]color.NRGBA, len(ham.cmap))
	for i := range ham.cmap {
		r.Palette[i] = nrgbaAt(ham.cmap, i)
	}
	dataBits := int(s.head.NPlanes) - 2
	registers := hamRegisters(ham.cmap, 1<<dataBits)
	b := img.Bounds()
	commandsCopied := false
	for y := range r.Height {
		held := nrgbaAt(registers, 0)
		var hiddenStart int
		var beforeHidden color.NRGBA
		for x := range r.Width {
			i := y*r.Width + x
			c, ok := trueColor8(img.At(b.Min.X+x, b.Min.Y+y))
			if !ok {
				return r, nativeexport.Invalid("color-precision", "HAM ILBM requires 8-bit RGB and binary alpha", x, y, 1, 1)
			}
			r.Mask[i] = c.A
			original := hamColor(registers, ham.commands[i], dataBits, held)
			if c.A == 0 {
				if x == hiddenStart {
					beforeHidden = held
				}
				held = original
				continue
			}
			if original != c {
				if len(s.chunks) != 0 {
					return r, nativeexport.Invalid("ham-command", "retaining HAM color cycles requires the original pixel commands", x, y, 1, 1)
				}
				var codes [4]byte
				start := x
				count := hamTransition(&codes, registers, dataBits, held, c, 1)
				if count == 0 && hiddenStart < x {
					start = hiddenStart
					count = hamTransition(&codes, registers, dataBits, beforeHidden, c, x-start+1)
				}
				if count == 0 {
					return r, nativeexport.Invalid("ham-command", "pixel cannot be represented exactly in the source HAM mode and palette", x, y, 1, 1)
				}
				if !commandsCopied {
					r.Indices = slices.Clone(ham.commands)
					commandsCopied = true
				}
				for j := start; j <= x; j++ {
					// Repeating the final command holds its color.
					r.Indices[y*r.Width+j] = codes[min(j-start, count-1)]
				}
			}
			held = c
			hiddenStart = x + 1
		}
	}
	return r, nil
}
