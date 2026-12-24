package iff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/iffdata"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads IFF bitmap metadata or the initial ANIM frame's metadata.
// It skips raster chunks without allocating or decompressing pixels. On a
// sequential reader it may consume raster chunks to find later metadata.
func DecodeConfig(r io.Reader) (image.Config, error) {
	return iffConfig(r, false, true)
}

func iffConfig(r io.Reader, animFrame, allowWrapper bool) (image.Config, error) {
	b, err := imagereader.Header(r, 12)
	if err != nil {
		return image.Config{}, err
	}
	if string(b[:4]) != "FORM" {
		return image.Config{}, errors.New("not an IFF FORM")
	}
	size := int64(binary.BigEndian.Uint32(b[4:8]))
	kind := string(b[8:12])
	if size < 4 {
		return image.Config{}, errors.New("invalid IFF FORM size")
	}
	if kind != "ILBM" && kind != "PBM " && kind != "ACBM" && !isDirect(kind) && (kind != "ANIM" || animFrame) {
		return image.Config{}, fmt.Errorf("unsupported IFF FORM %q", kind)
	}
	p := &parsed{formType: kind}
	if kind == "DEEP" {
		p.deep = new(iffdata.Deep)
	}
	var nestedConfig image.Config
	var nestedErr error
	var nestedCount int
	var hasBitmapChunks bool
	remaining := size - 4
	for remaining > 0 {
		if remaining < 8 {
			return image.Config{}, errors.New("incomplete IFF chunk header")
		}
		head, err := imagereader.Header(r, 8)
		if err != nil {
			return image.Config{}, err
		}
		n := int64(binary.BigEndian.Uint32(head[4:8]))
		remaining -= 8
		if n > remaining || n > imagelimit.MaxBytes {
			return image.Config{}, errors.New("IFF chunk exceeds FORM or byte limit")
		}
		chunk := &io.LimitedReader{R: r, N: n}
		id := string(head[:4])
		if id == "BMHD" || id == "BODY" || id == "ABIT" {
			hasBitmapChunks = true
		}
		if p.deep != nil {
			switch id {
			case "DBOD":
				return p.directConfig()
			case "DGBL", "DLOC", "DPEL", "TVDC":
				b, err := imagereader.Header(chunk, int(min(n, 4+4*iffdata.MaxElements+1)))
				if err != nil {
					return image.Config{}, err
				}
				if err = p.deep.Header(id, b); err != nil {
					return image.Config{}, err
				}
			}
			if _, err := io.CopyN(io.Discard, chunk, chunk.N); err != nil {
				return image.Config{}, err
			}
		} else if kind == "RGB8" && id == "BODY" && remaining == n+4 {
			// ADPro may overstate the FORM length by four bytes.
			return p.directConfig()
		} else if isDirect(kind) && id != "BMHD" {
			if _, err := io.CopyN(io.Discard, chunk, n); err != nil {
				return image.Config{}, err
			}
		} else if id == "FORM" && (kind == "ANIM" || kind == "ILBM" && allowWrapper && !hasBitmapChunks && n >= 4) {
			formType, err := imagereader.Header(chunk, 4)
			if err != nil {
				return image.Config{}, err
			}
			if string(formType) == "ILBM" {
				inner := io.MultiReader(bytes.NewReader(append(head, formType...)), chunk)
				if kind == "ANIM" {
					// ANIM decoding uses its first ILBM FORM as the initial image.
					return iffConfig(inner, true, true)
				}
				nestedCount++
				if nestedCount == 1 {
					nestedConfig, nestedErr = iffConfig(inner, animFrame, false)
				}
			}
			if _, err := io.CopyN(io.Discard, chunk, chunk.N); err != nil {
				return image.Config{}, err
			}
		} else {
			switch id {
			case "BMHD":
				if n < 20 {
					return image.Config{}, errors.New("BMHD too short")
				}
				bm, err := imagereader.Header(chunk, 20)
				if err != nil {
					return image.Config{}, err
				}
				p.head = bmhd{W: binary.BigEndian.Uint16(bm[:2]), H: binary.BigEndian.Uint16(bm[2:4]), NPlanes: bm[8], Masking: bm[9], Compression: bm[10], Transparent: binary.BigEndian.Uint16(bm[12:14])}
				if _, err := io.CopyN(io.Discard, chunk, n-20); err != nil {
					return image.Config{}, err
				}
			case "CMAP":
				if n%3 != 0 {
					return image.Config{}, errors.New("CMAP size is not divisible by 3")
				}
				// Bound the in-memory palette, including interface values and
				// their boxed colors, rather than only the on-disk RGB bytes.
				if _, err := imagelimit.Bytes(int(n/3), 24); err != nil {
					return image.Config{}, err
				}
				// Grow only as real entries arrive. A truncated chunk must not
				// allocate the amount of memory claimed by its length field.
				p.cmap = make(color.Palette, 0, min(int(n/3), 256))
				for i := int64(0); i < n/3; i++ {
					var rgb [3]byte
					if _, err := io.ReadFull(chunk, rgb[:]); err != nil {
						return image.Config{}, err
					}
					p.cmap = append(p.cmap, color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255})
				}
			case "CAMG":
				if n >= 4 {
					camg, err := imagereader.Header(chunk, 4)
					if err != nil {
						return image.Config{}, err
					}
					p.camg = binary.BigEndian.Uint32(camg)
					if _, err := io.CopyN(io.Discard, chunk, n-4); err != nil {
						return image.Config{}, err
					}
				} else if _, err := io.CopyN(io.Discard, chunk, n); err != nil {
					return image.Config{}, err
				}
			default:
				if id == "PCHG" || id == "SHAM" || id == "CTBL" {
					p.lineColors = &paletteChanges{}
				}
				if _, err := io.CopyN(io.Discard, chunk, n); err != nil {
					return image.Config{}, err
				}
			}
		}
		remaining -= n
		if n%2 != 0 && remaining > 0 {
			if _, err := imagereader.Header(r, 1); err != nil {
				return image.Config{}, err
			}
			remaining--
		}
	}
	if kind == "ANIM" {
		return image.Config{}, errors.New("IFF ANIM contains no ILBM frames")
	}
	if !hasBitmapChunks && nestedCount != 0 {
		if nestedCount > 1 {
			return image.Config{}, errMultipleWrappedILBM
		}
		return nestedConfig, nestedErr
	}
	if isDirect(kind) {
		return p.directConfig()
	}
	return bitmapConfig(p, animFrame)
}

func bitmapConfig(p *parsed, animFrame bool) (image.Config, error) {
	w, h, planes := int(p.head.W), int(p.head.H), int(p.head.NPlanes)
	if err := imagelimit.Dimensions(w, h); err != nil {
		return image.Config{}, err
	}
	if _, err := maskPlaneCount(p.head.Masking); err != nil {
		return image.Config{}, err
	}
	if planes == 0 || (planes > 8 && planes != 24) || (animFrame && planes > 8) {
		return image.Config{}, errors.New("unsupported IFF bitplane count")
	}
	if planes == 24 && p.head.Masking == maskHasTransparent {
		return image.Config{}, errors.New("transparent-color masking is not supported for 24-bit ILBM")
	}
	if p.head.Compression > 1 && !(p.head.Compression == 2 && p.formType == "ILBM") {
		return image.Config{}, errors.New("unsupported IFF compression")
	}
	if p.formType == "PBM " {
		if planes != 8 {
			return image.Config{}, errors.New("unsupported PBM bit depth")
		}
		if len(p.cmap) < 256 {
			pal := defaultPalette(256)
			copy(pal, p.cmap)
			p.cmap = pal
		}
	} else if planes <= 8 && len(p.cmap) == 0 {
		p.cmap = defaultPalette(1 << uint(planes))
	}
	var model color.Model = p.cmap
	switch {
	case p.formType == "PBM ":
		if hasAlpha(p) {
			model = color.NRGBAModel
		}
	case planes == 24:
		model = color.NRGBAModel
	case isHAM(p.camg):
		if planes != 6 && planes != 8 {
			return image.Config{}, errors.New("unsupported HAM bitplane count")
		}
		model = color.RGBAModel
		if hasAlpha(p) || p.lineColors != nil {
			model = color.NRGBAModel
		}
	case hasAlpha(p) || p.lineColors != nil:
		model = color.NRGBAModel
	case isEHB(p.camg) && planes == 6:
		model = ehbPalette(p.cmap)
	default:
		model = completeIndexedPalette(p.cmap, planes)
	}
	return image.Config{ColorModel: model, Width: w, Height: h}, nil
}
