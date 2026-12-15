package jpeg2000

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"

	jp2 "github.com/rabenauge/picsetgo/internal/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

var be = binary.BigEndian

type codestreamHeader struct {
	width, height uint32
	componentInfo []byte
	details       codestreamDetails
}

type codestreamDetails struct {
	Profile          uint16   `json:"profile"`
	Components       int      `json:"components"`
	BitsPerComponent []int    `json:"bitsPerComponent"`
	Signed           []bool   `json:"signed"`
	TileWidth        uint32   `json:"tileWidth"`
	TileHeight       uint32   `json:"tileHeight"`
	ColorSpaces      []uint32 `json:"colorSpaces,omitempty"`
}

// CodestreamAdapter reads the SIZ marker of a raw J2K codestream. It leaves
// the reader positioned at the marker following SIZ.
type CodestreamAdapter struct{}

func (CodestreamAdapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "j2k", SupportedStandards: []string{"J2K"}, SupportsRawMetadata: false, SupportsUnicode: false, CanRead: true}.Describe()
}

func (CodestreamAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if src == nil {
		return nil, fmt.Errorf("JPEG 2000: missing input stream")
	}
	h, err := readSIZ(streamio.WithContext(ctx, src))
	if err != nil {
		return nil, err
	}
	return h.metadata("j2k")
}

func (h codestreamHeader) metadata(format string) (*metadata.Metadata, error) {
	details, err := json.Marshal(h.details)
	if err != nil {
		return nil, err
	}
	tech := &metadata.TechnicalMetadata{Compression: "JPEG 2000", ByteOrder: "big"}
	tech.SetChannelDepths(h.details.BitsPerComponent...)
	if len(h.details.ColorSpaces) == 1 {
		if h.details.ColorSpaces[0] == 16 {
			tech.ColorSpace = 1
		}
		tech.ColorModel = map[uint32]string{16: "RGB", 17: "Gray", 18: "YCbCr"}[h.details.ColorSpaces[0]]
	}
	return (&metadata.Metadata{Technical: tech,
		Format: format, Width: int(h.width), Height: int(h.height), DecoderFields: details,
	}).WithDetails(), nil
}

func readSIZ(src io.Reader) (codestreamHeader, error) {
	var h codestreamHeader
	var signature [4]byte
	if err := readHeader(src, signature[:]); err != nil {
		return h, err
	}
	if !bytes.Equal(signature[:], []byte(jp2.J2KSignature)) {
		return h, fmt.Errorf("%w: expected a JPEG 2000 codestream", metadata.ErrUnsupported)
	}
	var fixed [38]byte // Includes Lsiz and all fields preceding the component table.
	if err := readHeader(src, fixed[:]); err != nil {
		return h, err
	}
	count := int(be.Uint16(fixed[36:]))
	if count == 0 || count > 16384 || int(be.Uint16(fixed[:])) != len(fixed)+3*count {
		return h, fmt.Errorf("JPEG 2000: invalid SIZ segment size or component count")
	}
	width, height := be.Uint32(fixed[4:]), be.Uint32(fixed[8:])
	x, y := be.Uint32(fixed[12:]), be.Uint32(fixed[16:])
	tw, th := be.Uint32(fixed[20:]), be.Uint32(fixed[24:])
	tx, ty := be.Uint32(fixed[28:]), be.Uint32(fixed[32:])
	if x >= width || y >= height || tx > x || ty > y ||
		uint64(tx)+uint64(tw) <= uint64(x) || uint64(ty)+uint64(th) <= uint64(y) {
		return h, fmt.Errorf("JPEG 2000: invalid SIZ image or tile geometry")
	}
	h.width, h.height = width-x, height-y
	if max(h.width, h.height) > math.MaxInt32 {
		return h, fmt.Errorf("%w: JPEG 2000 dimensions exceed 32-bit range", metadata.ErrUnsupported)
	}
	table := make([]byte, count*3)
	if err := readHeader(src, table); err != nil {
		return h, err
	}
	h.componentInfo = make([]byte, count)
	h.details = codestreamDetails{
		Profile: be.Uint16(fixed[2:]), Components: count, TileWidth: tw, TileHeight: th,
		BitsPerComponent: make([]int, count), Signed: make([]bool, count),
	}
	for i := range h.componentInfo {
		raw := table[3*i:]
		if raw[1] == 0 || raw[2] == 0 {
			return h, fmt.Errorf("JPEG 2000: invalid SIZ component sampling")
		}
		precision := int(raw[0]&127) + 1
		if precision > 38 {
			return h, fmt.Errorf("JPEG 2000: invalid SIZ component precision")
		}
		h.componentInfo[i] = raw[0]
		h.details.BitsPerComponent[i] = precision
		h.details.Signed[i] = raw[0]&128 != 0
	}
	return h, nil
}

func readHeader(src io.Reader, dst []byte) error {
	_, err := io.ReadFull(src, dst)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
