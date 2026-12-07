package amigaicon

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

const argbHeaderSize = 10

// IconMetadata holds an optional selected-state image for a true-color icon.
// The primary image and the selected state are independent Workbench images.
type IconMetadata struct {
	Selected image.Image
}

func (IconMetadata) SystemName() string { return "Amiga Workbench" }

func (m IconMetadata) Fields() map[string]any {
	return map[string]any{"hasSelectedImage": m.Selected != nil}
}

func decodeARGBImage(data []byte, width, height int) (*image.NRGBA, error) {
	if len(data) <= argbHeaderSize {
		return nil, errors.New("truncated ARGB image header or stream")
	}
	if binary.BigEndian.Uint32(data[:4]) != 1 {
		return nil, errors.New("unsupported ARGB compression")
	}
	payload := data[argbHeaderSize:]
	declared := uint64(binary.BigEndian.Uint32(data[4:8]))
	// OS4 records the compressed size minus one. AROS also writes the
	// complete size, so accept both and bound zlib by the actual chunk.
	if n := uint64(len(payload)); declared != n && declared+1 != n {
		return nil, errors.New("incorrect ARGB compressed size")
	}
	source := bytes.NewReader(payload)
	reader, err := zlib.NewReader(source)
	if err != nil {
		return nil, fmt.Errorf("invalid ARGB zlib stream: %w", err)
	}
	defer reader.Close()
	// FACE limits both dimensions to 1–256. Fill the final pixel storage
	// directly before reordering alpha-first samples to Go's NRGBA layout.
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	if _, err := io.ReadFull(reader, img.Pix); err != nil {
		return nil, fmt.Errorf("incomplete ARGB raster: %w", err)
	}
	var extra [1]byte
	if n, err := io.ReadFull(reader, extra[:]); n != 0 {
		return nil, errors.New("ARGB raster exceeds FACE dimensions")
	} else if err != io.EOF {
		return nil, fmt.Errorf("invalid ARGB zlib trailer: %w", err)
	}
	if source.Len() != 0 {
		return nil, errors.New("trailing bytes after ARGB zlib stream")
	}
	for i := 0; i < len(img.Pix); i += 4 {
		pixel := img.Pix[i : i+4]
		pixel[0], pixel[1], pixel[2], pixel[3] = pixel[1], pixel[2], pixel[3], pixel[0]
	}
	return img, nil
}
