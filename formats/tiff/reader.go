package tiff

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bigtiff"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/previewcodec/tiffcodec"
)

// Decode reads the first TIFF page as a *picsetgo.Image. Seekable sources
// use random access when possible. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	d := Decoder{}
	if section == nil {
		return imagereader.Decode(r, d)
	}
	img, claimed, err := d.DecodeReaderAt(section, section.Size())
	if !claimed && err == nil {
		err = errNotTIFF
	}
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: d.Format(), Err: err}
	}
	return img, nil
}

// DecodeConfig reads the first page's dimensions and color model without
// decoding pixels. Forward-only sources are buffered for directory access.
func DecodeConfig(r io.Reader) (image.Config, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return image.Config{}, err
	}
	if section != nil {
		var sig [4]byte
		if _, err := section.ReadAt(sig[:], 0); err != nil {
			return image.Config{}, err
		}
		if bigtiff.Match(sig[:]) {
			return bigConfig(section, section.Size())
		}
		cfg, err := tiffcodec.Config(section)
		if err == nil || !hasTIFFDirectoryRepair(section) {
			return cfg, err
		}
		r = section
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	return (Decoder{}).ImageConfig(data)
}

func bigConfig(src io.ReaderAt, size int64) (image.Config, error) {
	page, err := bigtiff.FirstDirectory(src, size)
	if err != nil {
		return image.Config{}, err
	}
	r, err := classicView(page, false)
	if err != nil {
		return image.Config{}, err
	}
	return tiffcodec.Config(r)
}

// MatchReaderAtPrefix recognizes the byte-order signatures of TIFF and BigTIFF.
func (d Decoder) MatchReaderAtPrefix(data []byte) bool { return d.Match(data) }

// DecodeReaderAt decodes the first page of a TIFF or BigTIFF. It buffers input
// for the legacy directory repairs when direct decoding fails.
func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	section := io.NewSectionReader(r, 0, size)
	var signature [4]byte
	n, err := section.ReadAt(signature[:], 0)
	if err != nil && err != io.EOF {
		return nil, false, err
	}
	if !d.Match(signature[:n]) {
		return nil, false, nil
	}
	if size > imagelimit.MaxBytes {
		return nil, true, imagelimit.ErrInputTooLarge
	}
	if bigtiff.Match(signature[:]) {
		img, err := d.decodeBigTIFF(r, size)
		return img, true, err
	}
	img, err := d.decodeImage(section, picsetgo.DecodeLimits{})
	if err == nil || !hasTIFFDirectoryRepair(section) {
		return img, true, err
	}
	data, err := imagelimit.ReadInput(section)
	if err != nil {
		return nil, true, err
	}
	img, err = d.Decode(data)
	return img, true, err
}

// Inspect only the first directory before deciding whether the buffered
// compatibility path can repair this file.
func hasTIFFDirectoryRepair(src *io.SectionReader) bool {
	var header [8]byte
	if _, err := src.ReadAt(header[:], 0); err != nil {
		return false
	}
	order, offset := firstTIFFDirectory(header[:])
	var count [2]byte
	if _, err := src.ReadAt(count[:], offset); err != nil {
		return false
	}
	const nextOffsetSize, entrySize = 4, 12
	size := len(count) + int(order.Uint16(count[:]))*entrySize + nextOffsetSize
	if offset+int64(size) > src.Size() {
		return false
	}
	directory := make([]byte, size)
	copy(directory, count[:])
	if _, err := src.ReadAt(directory[len(count):], offset+int64(len(count))); err != nil {
		return false
	}
	repaired, _ := replacementTIFFDirectory(directory, order, uint64(src.Size()))
	return repaired != nil
}
