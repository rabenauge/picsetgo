package psd

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo/internal/photoshopresource"
)

// ErrNoThumbnail indicates that the image resources contain no embedded thumbnail.
var ErrNoThumbnail = errors.New("psd: no embedded thumbnail")

// Independent limits let callers extract a preview from a large document while
// bounding both JPEG work and the memory retained alongside the composite.
const (
	maxResourceBlocks  = 65536
	maxMetadataBytes   = 16 << 20
	maxThumbnailBytes  = 8 << 20
	maxThumbnailSide   = 4096
	maxThumbnailPixels = 1 << 20
)

const (
	resourceResolution   = 1005
	resourceIPTC         = 1028
	resourceThumbnailBGR = 1033
	resourceThumbnailRGB = 1036
	resourceICC          = 1039
	resourceTransparency = 1047
	resourceAlphaIDs     = 1053
	resourceVersion      = 1057
	resourceEXIF         = 1058
	resourceEXIF3        = 1059
	resourceXMP          = 1060
)

type resourceState struct {
	meta              map[string]any
	metadataBytes     int64
	wantThumbnail     bool
	skipMetadataBlobs bool
	best              thumbnailHeader
	thumbnail         image.Image
	thumbnailError    error
	attempts          int
	pixelsTried       int
	bytesTried        int64
}

func readResources(r *cursor, size int64, wantThumbnail bool, meta map[string]any, skipMetadataBlobs bool) (image.Image, error) {
	section, err := r.section(size)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		meta = make(map[string]any)
	}
	s := resourceState{wantThumbnail: wantThumbnail, skipMetadataBlobs: skipMetadataBlobs, meta: meta}
	meta["hasThumbnail"] = false
	for i := 0; section.remaining() != 0; i++ {
		if i >= maxResourceBlocks {
			return nil, errors.New("psd: too many image resource blocks")
		}
		if err := s.readBlock(section); err != nil {
			return nil, err
		}
	}
	if wantThumbnail && s.thumbnail == nil {
		return nil, s.thumbnailError
	}
	return s.thumbnail, nil
}

func (s *resourceState) readBlock(r *cursor) error {
	sig, id, size, err := photoshopresource.Header(r)
	if err != nil {
		return err
	}
	if size+size%2 > r.remaining() {
		return io.ErrUnexpectedEOF
	}
	payload, err := r.section(size)
	if err != nil {
		return err
	}
	if sig == "8BIM" {
		switch {
		case id == resourceThumbnailBGR || id == resourceThumbnailRGB:
			err = s.readThumbnail(payload, id)
		case !s.wantThumbnail:
			err = s.readMetadata(payload, id)
		}
		if err != nil {
			return fmt.Errorf("psd: image resource %d: %w", id, err)
		}
	}
	return r.skip(payload.remaining() + size%2)
}

func (s *resourceState) readMetadata(r *cursor, id uint16) error {
	var b [16]byte
	be := binary.BigEndian
	size := r.remaining()
	var key string
	switch id {
	case resourceResolution:
		if size != 16 {
			return errors.New("invalid resolution record length")
		}
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return err
		}
		// The unit fields only select Photoshop's display units. Both 16.16
		// values are always stored in pixels per inch.
		s.meta["dpiX"] = float64(be.Uint32(b[:])) / 65536
		s.meta["dpiY"] = float64(be.Uint32(b[8:])) / 65536
		return nil
	case resourceTransparency:
		if size != 2 {
			return errors.New("invalid transparency index length")
		}
		if _, err := io.ReadFull(r, b[:2]); err != nil {
			return err
		}
		if index := be.Uint16(b[:]); index < 256 {
			s.meta["transparencyIndex"] = int(index)
		}
		return nil
	case resourceAlphaIDs:
		if size%4 != 0 || size > 56*4 {
			return errors.New("invalid alpha identifier count")
		}
		ids := make([]uint32, size/4)
		for i := range ids {
			if _, err := io.ReadFull(r, b[:4]); err != nil {
				return err
			}
			ids[i] = be.Uint32(b[:])
		}
		s.meta["alphaIdentifiers"] = ids
		return nil
	case resourceVersion:
		if _, err := io.ReadFull(r, b[:5]); err != nil {
			return err
		}
		if be.Uint32(b[:]) == 1 {
			if b[4] > 1 {
				return errors.New("invalid merged image flag")
			}
			s.meta["hasRealMergedData"] = b[4] == 1
			// Two length-prefixed UTF-16 names and a uint32 file version.
			for range 2 {
				n, err := r.length(false)
				if err != nil {
					return err
				}
				if err := r.skip(2 * n); err != nil {
					return err
				}
			}
			return r.skip(4)
		}
		return nil
	case resourceICC:
		key = "iccProfile"
	case resourceEXIF:
		key = "exif"
	case resourceEXIF3:
		key = "exif3"
	case resourceIPTC:
		key = "iptc"
	case resourceXMP:
		key = "xmp"
	default:
		return nil
	}
	if s.skipMetadataBlobs {
		return nil
	}
	if _, found := s.meta[key]; found {
		return nil
	}
	if id == resourceICC {
		s.meta["iccProfileSize"] = int(size)
	}
	if size > maxMetadataBytes-s.metadataBytes {
		s.meta["metadataOmitted"] = true
		return nil
	}
	data := make([]byte, int(size))
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	s.metadataBytes += size
	s.meta[key] = data
	return nil
}

type thumbnailHeader struct {
	id                    uint16
	format                uint32
	width, height, stride int
}

func (h thumbnailHeader) pixels() int { return h.width * h.height }

func parseThumbnailHeader(id uint16, b []byte, payloadBytes int64) (thumbnailHeader, error) {
	be := binary.BigEndian
	w, h := be.Uint32(b[4:]), be.Uint32(b[8:])
	if w == 0 || h == 0 || w > maxThumbnailSide || h > maxThumbnailSide || w*h > maxThumbnailPixels {
		return thumbnailHeader{}, fmt.Errorf("invalid thumbnail dimensions %dx%d", w, h)
	}
	format := be.Uint32(b[:])
	stride := (w*3 + 3) &^ 3
	if format > 1 || be.Uint16(b[24:]) != 24 || be.Uint16(b[26:]) != 1 {
		return thumbnailHeader{}, errors.New("unsupported thumbnail format")
	}
	if be.Uint32(b[12:]) != stride || be.Uint32(b[16:]) != stride*h ||
		int64(be.Uint32(b[20:])) != payloadBytes || payloadBytes <= 0 || payloadBytes > maxThumbnailBytes ||
		(format == 0 && payloadBytes != int64(stride*h)) {
		return thumbnailHeader{}, errors.New("invalid thumbnail data lengths")
	}
	return thumbnailHeader{id, format, int(w), int(h), int(stride)}, nil
}

func (s *resourceState) readThumbnail(r *cursor, id uint16) error {
	s.meta["hasThumbnail"] = true
	var b [28]byte
	if r.remaining() < int64(len(b)) {
		s.thumbnailError = errors.New("psd: truncated thumbnail header")
		return nil
	}
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return err
	}
	n := r.remaining()
	h, err := parseThumbnailHeader(id, b[:], n)
	if err != nil {
		s.thumbnailError = fmt.Errorf("psd: %w", err)
		return nil
	}
	if h.pixels() < s.best.pixels() || (h.pixels() == s.best.pixels() && id <= s.best.id) {
		return nil
	}
	if s.wantThumbnail {
		if err := r.limits.CheckRaster(h.width, h.height, 4); err != nil {
			s.thumbnailError = err
			return nil
		}
		// Multiple encodings may be present. Bound the total decoder work even
		// if the file contains many duplicates with progressively larger sizes.
		if s.attempts >= 64 || s.pixelsTried+h.pixels() > 4*maxThumbnailPixels || s.bytesTried+n > 4*maxThumbnailBytes {
			s.thumbnailError = errors.New("psd: thumbnail decoding budget exceeded")
			return nil
		}
		s.attempts++
		s.pixelsTried += h.pixels()
		s.bytesTried += n
		var img image.Image
		if h.format == 0 {
			img, err = h.decodeRaw(r)
			if err != nil {
				return err
			}
		} else {
			data := make([]byte, int(n))
			if _, err := io.ReadFull(r, data); err != nil {
				return err
			}
			img, err = h.decodeJPEG(data)
			if err != nil {
				s.thumbnailError = fmt.Errorf("psd: invalid thumbnail: %w", err)
				return nil
			}
		}
		s.thumbnail = img
	}
	s.best = h
	s.meta["thumbnailWidth"], s.meta["thumbnailHeight"] = h.width, h.height
	return nil
}

func (h thumbnailHeader) decodeRaw(r io.Reader) (image.Image, error) {
	dst := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	// The padded RGB stride fits in an NRGBA row. Expand from the end so
	// unread triples survive and the final raster doubles as the input buffer.
	pix := dst.Pix
	if _, err := io.ReadFull(r, pix[:h.stride*h.height]); err != nil {
		return nil, err
	}
	red, blue := 0, 2
	if h.id == resourceThumbnailBGR {
		red, blue = 2, 0
	}
	for y := h.height - 1; y >= 0; y-- {
		for x := h.width - 1; x >= 0; x-- {
			src := y*h.stride + 3*x
			out := y*dst.Stride + 4*x
			r, g, b := pix[src+red], pix[src+1], pix[src+blue]
			pix[out], pix[out+1], pix[out+2], pix[out+3] = r, g, b, 255
		}
	}
	return dst, nil
}

func (h thumbnailHeader) decodeJPEG(data []byte) (image.Image, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// jpeg.Decode allocates using the dimensions inside the JPEG. Validate
	// those independently of the already bounded outer thumbnail record.
	if cfg.Width != h.width || cfg.Height != h.height || cfg.ColorModel == color.CMYKModel {
		return nil, errors.New("JPEG configuration disagrees with thumbnail header")
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if h.id == resourceThumbnailRGB {
		return img, nil
	}
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+2] = dst.Pix[i+2], dst.Pix[i]
	}
	return dst, nil
}
