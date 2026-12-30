package tiff

import (
	"image"
	"image/color"
	"io"

	"github.com/klauspost/compress/zlib"
)

// packedStrip reads common single-strip RGBA8 layouts directly into the
// output raster. The caller has already checked the directory, dimensions,
// color model and allocation budget through tiffcodec.Config. Return nil
// for layouts that need the general TIFF decoder.
func packedStrip(r io.ReaderAt, cfg image.Config) (image.Image, error) {
	if cfg.Width*cfg.Height < 65536 || (cfg.ColorModel != color.NRGBAModel && cfg.ColorModel != color.RGBAModel) {
		return nil, nil
	}
	var header [8]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return nil, nil
	}
	order, ifd := firstTIFFDirectory(header[:])
	var count [2]byte
	if _, err := r.ReadAt(count[:], ifd); err != nil {
		return nil, nil
	}
	n := int(order.Uint16(count[:]))
	if n > 64 {
		return nil, nil
	}
	entries := make([]byte, n*12)
	if _, err := r.ReadAt(entries, ifd+2); err != nil {
		return nil, nil
	}
	var offset, size, compression, predictor uint32
	var alpha, fourSamples bool
	for len(entries) > 0 {
		e := entries[:12]
		entries = entries[12:]
		tag := order.Uint16(e)
		switch tag {
		case 258:
			fourSamples = order.Uint32(e[4:]) == 4
			continue
		case 322, 323, 324, 325: // tiles
			return nil, nil
		case 259, 273, 277, 278, 279, 284, 317, 338:
		default:
			continue
		}
		if order.Uint32(e[4:]) != 1 {
			return nil, nil
		}
		var v uint32
		switch order.Uint16(e[2:]) {
		case 3:
			v = uint32(order.Uint16(e[8:]))
		case 4:
			v = order.Uint32(e[8:])
		default:
			return nil, nil
		}
		switch tag {
		case 259:
			compression = v
		case 273:
			offset = v
		case 277:
			if v != 4 {
				return nil, nil
			}
		case 278:
			if v < uint32(cfg.Height) {
				return nil, nil
			}
		case 279:
			size = v
		case 284:
			if v != 1 {
				return nil, nil
			}
		case 317:
			if v != 1 && v != 2 {
				return nil, nil
			}
			predictor = v
		case 338:
			alpha = v == 1 || v == 2
		}
	}
	// The color model and ExtraSamples together distinguish four 8-bit
	// samples from RGB, which x/image also represents as image.RGBA.
	if !fourSamples || !alpha || offset < 8 || size == 0 || (compression != 1 && compression != 8 && compression != 32946) {
		return nil, nil
	}
	pixels := 4 * cfg.Width * cfg.Height
	if compression == 1 && uint64(size) != uint64(pixels) {
		return nil, nil
	}
	var src io.Reader = io.NewSectionReader(r, int64(offset), int64(size))
	if compression != 1 {
		z, err := zlib.NewReader(src)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		src = z
	}
	pix := make([]byte, pixels)
	if _, err := io.ReadFull(src, pix); err != nil {
		return nil, err
	}
	// Read through the Adler checksum. Let x/image handle padded strips.
	var extra [1]byte
	if n, err := src.Read(extra[:]); n != 0 || err != io.EOF {
		if err != nil && err != io.EOF {
			return nil, err
		}
		return nil, nil
	}
	stride := 4 * cfg.Width
	if predictor == 2 {
		for y := range cfg.Height {
			row := pix[y*stride:][:stride]
			for i := 4; i < len(row); i++ {
				row[i] += row[i-4]
			}
		}
	}
	rect := image.Rect(0, 0, cfg.Width, cfg.Height)
	if cfg.ColorModel == color.NRGBAModel {
		return &image.NRGBA{Pix: pix, Stride: stride, Rect: rect}, nil
	}
	return &image.RGBA{Pix: pix, Stride: stride, Rect: rect}, nil
}
