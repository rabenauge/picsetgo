// Package krita decodes the saved canvas image of a Krita document.
package krita

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pngimage"
	"github.com/rabenauge/picsetgo/internal/zippreview"
)

const (
	zipSignature   = "PK\x03\x04"
	mimeType       = "application/x-krita"
	projectionName = "mergedimage.png"
	mimeEntry      = "mimetype"
	mimeHeaderSize = 30 + len(mimeEntry)
)

var errNotKrita = errors.New("not a Krita document")

// Decoder implements Picsetgo's Krita canvas importer.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "krita" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(true),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "Krita document (saved canvas)",
		Extensions:  []string{".kra"},
		MimeTypes:   []string{mimeType},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (d Decoder) MatchSignature(data []byte) bool {
	if !d.MatchReaderAtPrefix(data) || len(data) > imagelimit.MaxBytes {
		return false
	}
	if hasMIMEPrefix(data) {
		return true
	}
	// Repacked archives can put the MIME entry elsewhere or compress it.
	_, err := openKritaArchive(bytes.NewReader(data), int64(len(data)))
	return err == nil
}

func hasMIMEPrefix(data []byte) bool {
	start, ok := mimePrefixOffset(data)
	end := start + len(mimeType)
	return ok && end <= len(data) && string(data[start:end]) == mimeType
}

// mimePrefixOffset locates the MIME value in the first local ZIP entry.
// The extra field length can vary, for example with ZIP64 archives.
func mimePrefixOffset(data []byte) (int, bool) {
	if len(data) < mimeHeaderSize || string(data[:len(zipSignature)]) != zipSignature ||
		string(data[30:mimeHeaderSize]) != mimeEntry ||
		int(binary.LittleEndian.Uint16(data[26:28])) != len(mimeEntry) ||
		binary.LittleEndian.Uint16(data[8:10]) != zip.Store {
		return 0, false
	}
	flags := binary.LittleEndian.Uint16(data[6:8])
	if flags&1 != 0 {
		return 0, false
	}
	if flags&(1<<3) == 0 {
		// A data descriptor can supply sizes after the payload. ZIP64 can
		// supply them in an extra field instead of the 32-bit size slots.
		size := binary.LittleEndian.Uint32(data[22:26])
		if size != uint32(len(mimeType)) && size != ^uint32(0) {
			return 0, false
		}
	}
	return mimeHeaderSize + int(binary.LittleEndian.Uint16(data[28:30])), true
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.decodeArchive(bytes.NewReader(data), int64(len(data)))
}

func (d Decoder) decodeArchive(r io.ReaderAt, size int64) (*picsetgo.Image, error) {
	z, err := openKritaArchive(r, size)
	if err != nil {
		return nil, err
	}
	return d.decodeCanvas(z)
}

func (d Decoder) decodeCanvas(z *zip.Reader) (*picsetgo.Image, error) {
	file, err := projectionFile(z)
	if err != nil {
		return nil, err
	}
	r, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", projectionName, err)
	}
	// Peek at the first PNG chunk so the usual projection needs only one
	// pass through the ZIP inflater. Larger images need an exact size check.
	reader := bufio.NewReader(r)
	prefix, _ := reader.Peek(33)
	if !pngimage.FitsHeader(prefix) {
		_, err := pngimage.DecodeConfig(reader)
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", projectionName, err)
		}
		r, err = file.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", projectionName, err)
		}
		reader.Reset(r)
	}
	defer r.Close()
	img, err := png.Decode(reader)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", projectionName, err)
	}
	// PNG decoding can finish before the ZIP reader checks the member CRC.
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return nil, fmt.Errorf("%s: %w", projectionName, err)
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta:   map[string]any{"width": img.Bounds().Dx(), "height": img.Bounds().Dy()},
	}, nil
}

func openKritaArchive(r io.ReaderAt, size int64) (*zip.Reader, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	z, err := zip.NewReader(r, size)
	// Only exact root entries are opened, with no file extraction.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fmt.Errorf("Krita archive: %w", err)
	}
	if err := checkKrita(z); err != nil {
		return nil, err
	}
	return z, nil
}

func archiveMember(z *zip.Reader, name string) (*zip.File, error) {
	var found *zip.File
	for _, file := range z.File {
		if file.Name != name {
			continue
		}
		if found != nil {
			return nil, fmt.Errorf("Krita archive contains duplicate %q entries", name)
		}
		found = file
	}
	return found, nil
}

func checkKrita(z *zip.Reader) error {
	mime, err := archiveMember(z, mimeEntry)
	if err != nil {
		return err
	}
	// Some Krita templates leave mimetype empty. Their document header still
	// identifies the editor and image format.
	if mime == nil || mime.UncompressedSize64 == 0 {
		return checkDocumentHeader(z)
	}
	if mime.UncompressedSize64 != uint64(len(mimeType)) {
		return errNotKrita
	}
	r, err := mime.Open()
	if err != nil {
		return fmt.Errorf("Krita mimetype: %w", err)
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("Krita mimetype: %w", err)
	}
	if string(raw) != mimeType {
		return errNotKrita
	}
	return nil
}

func checkDocumentHeader(z *zip.Reader) error {
	doc, err := archiveMember(z, "maindoc.xml")
	if err != nil {
		return err
	}
	if doc == nil {
		return errNotKrita
	}
	r, err := doc.Open()
	if err != nil {
		return fmt.Errorf("Krita document header: %w", err)
	}
	defer r.Close()
	x := xml.NewDecoder(io.LimitReader(r, 1<<20))
	var root xml.Name
	for {
		token, err := x.Token()
		if err != nil {
			return fmt.Errorf("Krita document header: %w", err)
		}
		switch el := token.(type) {
		case xml.StartElement:
			if root.Local == "" {
				editor := xml.Attr{Name: xml.Name{Local: "editor"}, Value: "Krita"}
				if el.Name.Local != "DOC" || !slices.Contains(el.Attr, editor) {
					return errNotKrita
				}
				root = el.Name
				continue
			}
			mime := xml.Attr{Name: xml.Name{Local: "mime"}, Value: "application/x-kra"}
			if el.Name == (xml.Name{Space: root.Space, Local: "IMAGE"}) && slices.Contains(el.Attr, mime) {
				return nil
			}
			return errNotKrita
		case xml.EndElement:
			return errNotKrita
		}
	}
}

func projectionFile(z *zip.Reader) (*zip.File, error) {
	file, err := archiveMember(z, projectionName)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, fmt.Errorf("Krita archive is missing %q", projectionName)
	}
	if file.UncompressedSize64 > imagelimit.MaxBytes {
		return nil, fmt.Errorf("%s: %w", projectionName, imagelimit.ErrInputTooLarge)
	}
	return file, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (Decoder) PreviewCanvas(data []byte) (*zip.File, image.Point, error) {
	z, err := openKritaArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, image.Point{}, err
	}
	f, err := projectionFile(z)
	return f, image.Point{}, err
}

// CollectionEntries keeps the saved canvas first and exposes the optional
// preview.png independently of the layer data.
func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	z, err := openKritaArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	cfg, err := projectionConfig(z)
	if err != nil {
		return nil, err
	}
	out := []picsetgo.CollectionEntry{{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Width: cfg.Width, Height: cfg.Height}}}
	thumb, err := archiveMember(z, "preview.png")
	if err != nil {
		return out, nil
	}
	return zippreview.AppendThumbnail(out, thumb, d.Format()), nil
}
