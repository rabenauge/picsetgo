package iff

import (
	"context"
	"encoding/binary"
	"io"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.MimeTypes = []string{"image/x-ilbm"}
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsTransparency: true, MaxBitDepth: 8}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if w == nil || img == nil || img.Image == nil {
		return nativeexport.InvalidOptions("ILBM requires a writer and image")
	}
	opts := picsetgo.ILBMEncodeOptions{}
	if options != nil {
		typed, ok := options.(*picsetgo.ILBMEncodeOptions)
		if !ok {
			return nativeexport.InvalidOptions("ILBM expects *ILBMEncodeOptions")
		}
		if typed != nil {
			opts = *typed
		}
	}
	metadata, err := exportBitmapMetadata(img.Meta)
	if err != nil {
		return err
	}
	hardware := img.Hardware
	if anim, ok := hardware.(*hamAnimation); ok {
		hardware = anim.StillMetadata()
	}
	if source, ok := hardware.(*trueColorSource); ok && !hasILBMDisplayProfile(opts) {
		return encodeTrueColor24(w, img.Image, opts, metadata, source)
	}
	if opts.Planes == 24 {
		return encodeTrueColor24(w, img.Image, opts, metadata, nil)
	}
	if source, ok := hardware.(*scanlineBitmap); ok {
		return source.encode(w, img.Image, opts, metadata)
	}
	if source, ok := hardware.(*sourceBitmap); ok {
		if len(source.chunks) != 0 || !hasILBMDisplayProfile(opts) {
			raster, err := source.raster(img.Image)
			if err != nil {
				return err
			}
			return source.encode(w, raster, opts, metadata)
		}
	}
	if opts.ModeID != "" || opts.Interlaced || opts.Planes != 0 || opts.Palette != nil {
		mode := opts.ModeID
		if mode == "" {
			mode = "ocs-indexed"
			if opts.Hardware == "aga" {
				mode = "aga-indexed"
			}
		}
		profile := planar.Profile{ModeID: mode, Hardware: opts.Hardware, VideoStandard: opts.VideoStandard, Interlaced: opts.Interlaced}
		raster, err := planar.PrepareContext(context.Background(), img.Image, opts.Palette, profile, opts.Planes)
		if err != nil {
			return err
		}
		raster.Preserved = metadata.chunks
		return EncodeIndexedContext(context.Background(), w, raster, profile, opts.Compression)
	}
	keepAspect := opts.Hardware == "" && opts.VideoStandard == ""
	if opts.Hardware == "" {
		opts.Hardware = "ocs"
	}
	if opts.VideoStandard == "" {
		opts.VideoStandard = "pal"
	}
	if opts.Compression == "" {
		opts.Compression = "none"
	}
	if (opts.Hardware != "ocs" && opts.Hardware != "ecs" && opts.Hardware != "aga") ||
		(opts.VideoStandard != "pal" && opts.VideoStandard != "ntsc") || (opts.Compression != "none" && opts.Compression != "byterun1") {
		return nativeexport.InvalidOptions("select OCS/ECS/AGA, PAL/NTSC and none/byterun1 compression")
	}
	pageHeight, aspectY := 256, byte(44)
	if opts.VideoStandard == "ntsc" {
		pageHeight, aspectY = 200, 52
	}
	b := img.Bounds()
	if b.Dx() < 1 || b.Dx() > 320 || b.Dy() < 1 || b.Dy() > pageHeight {
		return nativeexport.Invalid("dimensions", "image must fit the selected 320-pixel Lowres page", -1, -1, 0, 0)
	}
	limit := 32
	if opts.Hardware == "aga" {
		limit = 256
	}
	raster, err := prepareExportRaster(img, limit, opts.Hardware == "aga")
	if err != nil {
		return err
	}
	compressed := opts.Compression == "byterun1"
	// All geometry is bounded by a 320x256 page. Only indices, alpha, palettes
	// and row scratch buffers are retained; the encoded BODY is not buffered.
	bmhd := make([]byte, 20)
	binary.BigEndian.PutUint16(bmhd[0:2], uint16(raster.width))
	binary.BigEndian.PutUint16(bmhd[2:4], uint16(raster.height))
	bmhd[8], bmhd[14], bmhd[15] = byte(raster.planes), 44, aspectY
	if keepAspect {
		bmhd[14], bmhd[15] = metadata.aspect(bmhd[14], bmhd[15])
	}
	if raster.hasMask {
		bmhd[9] = 1
	}
	if compressed {
		bmhd[10] = 1
	}
	binary.BigEndian.PutUint16(bmhd[16:18], 320)
	binary.BigEndian.PutUint16(bmhd[18:20], uint16(pageHeight))
	palette := make([]byte, len(raster.palette)*3)
	for i, c := range raster.palette {
		palette[i*3], palette[i*3+1], palette[i*3+2] = c.R, c.G, c.B
	}
	// Full Amiga display database ModeIDs, not the host's default monitor.
	modeID := uint32(0x00021000) // PAL_MONITOR_ID | LORES_KEY
	if opts.VideoStandard == "ntsc" {
		modeID = 0x00011000
	}
	camg := make([]byte, 4)
	binary.BigEndian.PutUint32(camg, modeID)
	return writeBitmap(w, bmhd, palette, camg, func(visit func([]byte) error) error {
		return raster.rows(compressed, visit)
	}, metadata.chunks...)
}

func hasILBMDisplayProfile(opts picsetgo.ILBMEncodeOptions) bool {
	return opts.ModeID != "" || opts.Hardware != "" || opts.VideoStandard != "" || opts.Interlaced || opts.Planes != 0 || opts.Palette != nil
}

// writeBitmap sizes BODY before it writes to the caller's (possibly unseekable)
// stream. Both passes read the same prepared raster.
func writeBitmap(w io.Writer, bmhd, palette, camg []byte, rows func(func([]byte) error) error, preserved ...planar.Chunk) error {
	bodySize := 0
	if err := rows(func(row []byte) error {
		var err error
		bodySize, err = imagelimit.Add(bodySize, len(row))
		return err
	}); err != nil {
		return err
	}
	chunks := []planar.Chunk{{ID: "BMHD", Data: bmhd}, {ID: "CMAP", Data: palette}, {ID: "CAMG", Data: camg}}
	chunks = append(chunks, preserved...)
	formSize := 4 + 8 + bodySize + bodySize%2
	for _, chunk := range chunks {
		if chunk.Data != nil {
			var err error
			formSize, err = imagelimit.Add(formSize, 8, len(chunk.Data), len(chunk.Data)%2)
			if err != nil {
				return err
			}
		}
	}
	header := []byte("FORM\x00\x00\x00\x00ILBM")
	binary.BigEndian.PutUint32(header[4:8], uint32(formSize))
	if err := nativeexport.Write(w, header); err != nil {
		return err
	}
	for _, chunk := range chunks {
		if chunk.Data == nil {
			continue
		}
		if err := writeExportChunk(w, chunk.ID, chunk.Data); err != nil {
			return err
		}
	}
	bodyHeader := []byte("BODY\x00\x00\x00\x00")
	binary.BigEndian.PutUint32(bodyHeader[4:8], uint32(bodySize))
	if err := nativeexport.Write(w, bodyHeader); err != nil {
		return err
	}
	if err := rows(func(row []byte) error { return nativeexport.Write(w, row) }); err != nil {
		return err
	}
	if bodySize%2 != 0 {
		return nativeexport.Write(w, []byte{0})
	}
	return nil
}

func writeExportChunk(w io.Writer, id string, data []byte) error {
	header := make([]byte, 8)
	copy(header, id)
	binary.BigEndian.PutUint32(header[4:8], uint32(len(data)))
	if err := nativeexport.Write(w, header); err != nil {
		return err
	}
	if err := nativeexport.Write(w, data); err != nil {
		return err
	}
	if len(data)%2 != 0 {
		return nativeexport.Write(w, []byte{0})
	}
	return nil
}
