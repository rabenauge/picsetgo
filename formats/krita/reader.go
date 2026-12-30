package krita

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pngimage"
)

// MatchReaderAtPrefix identifies a ZIP candidate. The archive itself supplies
// the Krita identification.
func (Decoder) MatchReaderAtPrefix(data []byte) bool {
	return len(data) >= len(zipSignature) && string(data[:len(zipSignature)]) == zipSignature
}

// DecodeReaderAt reports whether the archive was recognized as Krita. A
// native Krita MIME prefix also recognizes a file with a damaged directory.
func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	z, err := openKritaArchive(r, size)
	if err != nil {
		return nil, hasMIMEPrefixAt(r), err
	}
	img, err := d.decodeCanvas(z)
	return img, true, err
}

func hasMIMEPrefixAt(r io.ReaderAt) bool {
	var header [mimeHeaderSize]byte
	if n, _ := r.ReadAt(header[:], 0); n != len(header) {
		return false
	}
	offset, ok := mimePrefixOffset(header[:])
	if !ok {
		return false
	}
	var value [len(mimeType)]byte
	n, _ := r.ReadAt(value[:], int64(offset))
	return n == len(value) && string(value[:]) == mimeType
}

// Decode reads the saved canvas as a *picsetgo.Image. Seekable ReaderAt
// sources use the ZIP directory directly. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	source, size, err := archiveInput(r)
	if err != nil {
		return nil, err
	}
	img, err := (Decoder{}).decodeArchive(source, size)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: "krita", Err: err}
	}
	return img, nil
}

// DecodeConfig reports the dimensions and color model of the saved canvas.
func DecodeConfig(r io.Reader) (image.Config, error) {
	source, size, err := archiveInput(r)
	if err != nil {
		return image.Config{}, err
	}
	z, err := openKritaArchive(source, size)
	if err != nil {
		return image.Config{}, err
	}
	return projectionConfig(z)
}

func projectionConfig(z *zip.Reader) (image.Config, error) {
	file, err := projectionFile(z)
	if err != nil {
		return image.Config{}, err
	}
	reader, err := file.Open()
	if err != nil {
		return image.Config{}, fmt.Errorf("%s: %w", projectionName, err)
	}
	defer reader.Close()
	cfg, err := pngimage.DecodeConfig(reader)
	if err != nil {
		return image.Config{}, fmt.Errorf("%s: %w", projectionName, err)
	}
	return cfg, nil
}

func archiveInput(r io.Reader) (io.ReaderAt, int64, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, 0, err
	}
	if section != nil {
		return section, section.Size(), nil
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, 0, err
	}
	return bytes.NewReader(data), int64(len(data)), nil
}
