package jpeg

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

const exifID = "Exif\x00\x00"
const appPayloadLimit = 65533

func exifTIFF(payload []byte) ([]byte, error) {
	tiff, ok := bytes.CutPrefix(payload, []byte(exifID))
	if !ok || len(payload) > appPayloadLimit {
		return nil, errors.New("jpeg: invalid EXIF header")
	}
	return tiff, nil
}

func parseEXIF(payload []byte) (metadata.Fields, error) {
	tiff, err := exifTIFF(payload)
	if err != nil {
		return nil, err
	}
	return packet.ParseEXIF(tiff, appPayloadLimit)
}

func rewriteEXIF(payload []byte, p metadata.Patch) ([]byte, error) {
	var tiff []byte
	if payload != nil {
		var err error
		tiff, err = exifTIFF(payload)
		if err != nil {
			return nil, err
		}
	}
	b, err := packet.RewriteEXIF(tiff, p, appPayloadLimit)
	if err != nil || b == nil {
		return nil, err
	}
	if len(b) > appPayloadLimit-len(exifID) {
		return nil, fmt.Errorf("%w: EXIF exceeds APP1 size limit", metadata.ErrUnsupported)
	}
	return append([]byte(exifID), b...), nil
}

func parseXMP(data []byte) (metadata.Fields, error) {
	return packet.ParseXMP(data, appPayloadLimit-len(xmpHeader))
}

func rewriteXMP(data []byte, p metadata.Patch) ([]byte, error) {
	return packet.RewriteXMP(data, p, appPayloadLimit-len(xmpHeader))
}
