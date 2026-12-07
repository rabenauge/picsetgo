package openraster

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const zipSignature = "PK\x03\x04"

var errNotOpenRaster = errors.New("not an OpenRaster archive")

func (Decoder) MatchReaderAtPrefix(data []byte) bool {
	return bytes.HasPrefix(data, []byte(zipSignature))
}

// Match the first stored ZIP entry even when the directory is missing.
func hasMIMEPrefix(r io.ReaderAt) bool {
	const localHeaderSize = 30
	var header [localHeaderSize + len(mimeName)]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return false
	}
	if string(header[:4]) != zipSignature || header[6]&1 != 0 ||
		binary.LittleEndian.Uint16(header[8:10]) != zip.Store ||
		binary.LittleEndian.Uint16(header[26:28]) != uint16(len(mimeName)) ||
		string(header[localHeaderSize:]) != mimeName {
		return false
	}
	if header[6]&8 == 0 {
		size := binary.LittleEndian.Uint32(header[22:26])
		if size != uint32(len(mimeType)) && size != ^uint32(0) {
			return false
		}
	}
	offset := len(header) + int(binary.LittleEndian.Uint16(header[28:30]))
	var value [len(mimeType)]byte
	_, err := r.ReadAt(value[:], int64(offset))
	return err == nil && string(value[:]) == mimeType
}

func openArchive(r io.ReaderAt, size int64) (*zip.Reader, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	z, err := zip.NewReader(r, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	file, err := archiveMIME(z)
	if err != nil {
		return nil, err
	}
	content, err := readMember(file, len(mimeType))
	if err != nil {
		return nil, err
	}
	if string(content) != mimeType {
		return nil, errNotOpenRaster
	}
	return z, nil
}

func archiveMIME(z *zip.Reader) (*zip.File, error) {
	var found *zip.File
	for _, file := range z.File {
		if file.Name != mimeName {
			continue
		}
		if found != nil {
			return nil, errors.New("OpenRaster archive has duplicate mimetype entries")
		}
		found = file
	}
	if found == nil || found.UncompressedSize64 != uint64(len(mimeType)) {
		return nil, errNotOpenRaster
	}
	return found, nil
}

func readMember(file *zip.File, limit int) ([]byte, error) {
	if file.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s exceeds size limit %d", file.Name, limit)
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func archiveMembers(z *zip.Reader) (map[string]*zip.File, error) {
	members := make(map[string]*zip.File, len(z.File))
	for _, f := range z.File {
		// Ignore unrelated entries with unsafe paths. Layer references must
		// resolve to exact, safe paths within the archive.
		if !fs.ValidPath(f.Name) || strings.ContainsRune(f.Name, '\\') {
			continue
		}
		if members[f.Name] != nil {
			return nil, fmt.Errorf("OpenRaster archive has duplicate %q entries", f.Name)
		}
		members[f.Name] = f
	}
	return members, nil
}
