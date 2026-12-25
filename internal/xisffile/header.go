// Package xisffile parses bounded monolithic XISF headers. It never follows
// external file paths or URLs.
package xisffile

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const Magic = "XISF0100"

type Info struct {
	Index          int                 `json:"index"`
	Count          int                 `json:"count"`
	ID             string              `json:"id,omitempty"`
	SampleFormat   string              `json:"sampleFormat"`
	ColorSpace     string              `json:"colorSpace"`
	Channels       int                 `json:"channels"`
	ByteOrder      string              `json:"byteOrder"`
	PixelStorage   string              `json:"pixelStorage"`
	Compression    string              `json:"compression,omitempty"`
	Bounds         string              `json:"bounds,omitempty"`
	Keywords       map[string][]string `json:"keywords,omitempty"`
	Properties     map[string]string   `json:"properties,omitempty"`
	FileProperties map[string]string   `json:"fileProperties,omitempty"`
}
type property struct {
	ID       string `xml:"id,attr"`
	Value    string `xml:"value,attr"`
	Text     string `xml:",chardata"`
	Location string `xml:"location,attr"`
}
type keyword struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}
type block struct {
	Encoding    string `xml:"encoding,attr"`
	Text        string `xml:",chardata"`
	Compression string `xml:"compression,attr"`
	Subblocks   string `xml:"subblocks,attr"`
	Checksum    string `xml:"checksum,attr"`
}
type Image struct {
	ID                                   string     `xml:"id,attr"`
	Geometry                             string     `xml:"geometry,attr"`
	SampleFormat                         string     `xml:"sampleFormat,attr"`
	ColorSpace                           string     `xml:"colorSpace,attr"`
	ByteOrder                            string     `xml:"byteOrder,attr"`
	PixelStorage                         string     `xml:"pixelStorage,attr"`
	Location                             string     `xml:"location,attr"`
	Bounds                               string     `xml:"bounds,attr"`
	Compression                          string     `xml:"compression,attr"`
	Subblocks                            string     `xml:"subblocks,attr"`
	Checksum                             string     `xml:"checksum,attr"`
	Text                                 string     `xml:",chardata"`
	Data                                 block      `xml:"Data"`
	Properties                           []property `xml:"Property"`
	Cards                                []keyword  `xml:"FITSKeyword"`
	Width, Height, Channels, Bytes, Size int        `xml:"-"`
	Offset, Length                       int        `xml:"-"`
	Low, High                            float64    `xml:"-"`
}
type Document struct {
	XMLName    xml.Name   `xml:"xisf"`
	Version    string     `xml:"version,attr"`
	Images     []Image    `xml:"Image"`
	Properties []property `xml:"Metadata>Property"`
	Raw        []byte     `xml:"-"`
}

func Parse(r io.Reader) (*Document, error) {
	var sig [16]byte
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(sig[8:])
	if string(sig[:8]) != Magic || n == 0 || n > 16<<20 {
		return nil, errors.New("XISF: invalid signature or header length")
	}
	d := &Document{Raw: make([]byte, n)}
	if _, err := io.ReadFull(r, d.Raw); err != nil {
		return nil, err
	}
	if err := xml.Unmarshal(d.Raw, d); err != nil {
		return nil, fmt.Errorf("XISF: %w", err)
	}
	if d.Version != "1.0" || len(d.Images) == 0 || len(d.Images) > 65535 {
		return nil, errors.New("XISF: invalid version or image count")
	}
	for i := range d.Images {
		if err := d.Images[i].parse(16 + int(n)); err != nil {
			return nil, fmt.Errorf("XISF image %d: %w", i, err)
		}
	}
	return d, nil
}

func (im *Image) parse(start int) error {
	g := strings.Split(im.Geometry, ":")
	if len(g) != 3 {
		return errors.New("expected width:height:channels")
	}
	for i, v := range []*int{&im.Width, &im.Height, &im.Channels} {
		n, err := strconv.Atoi(g[i])
		if err != nil || n < 1 {
			return errors.New("invalid geometry")
		}
		*v = n
	}
	if err := imagelimit.Dimensions(im.Width, im.Height); err != nil {
		return err
	}
	im.Bytes = map[string]int{"UInt8": 1, "UInt16": 2, "UInt32": 4, "UInt64": 8, "Float32": 4, "Float64": 8}[im.SampleFormat]
	if im.Bytes == 0 {
		return fmt.Errorf("unsupported sample format %q", im.SampleFormat)
	}
	if im.ColorSpace == "" {
		im.ColorSpace = "Gray"
	}
	if !(im.ColorSpace == "Gray" && im.Channels <= 2 || im.ColorSpace == "RGB" && (im.Channels == 3 || im.Channels == 4)) {
		return errors.New("unsupported color space or channels")
	}
	if im.ByteOrder == "" {
		im.ByteOrder = "little"
	}
	if im.PixelStorage == "" {
		im.PixelStorage = "Planar"
	}
	if im.ByteOrder != "big" && im.ByteOrder != "little" || im.PixelStorage != "Planar" && im.PixelStorage != "Normal" {
		return errors.New("invalid byte order or storage")
	}
	size, err := imagelimit.Bytes(im.Width, im.Height, im.Channels, im.Bytes)
	if err != nil {
		return err
	}
	im.Size = size
	if strings.HasPrefix(im.SampleFormat, "UInt") {
		im.High = math.Exp2(float64(8*im.Bytes)) - 1
	} else {
		im.High = 1
		if im.Bounds != "" {
			a, b, _ := strings.Cut(im.Bounds, ":")
			lo, e1 := strconv.ParseFloat(a, 64)
			hi, e2 := strconv.ParseFloat(b, 64)
			if e1 != nil || e2 != nil || !(lo < hi) || math.IsInf(hi-lo, 0) {
				return errors.New("invalid bounds")
			}
			im.Low, im.High = lo, hi
		}
	}
	switch {
	case strings.HasPrefix(im.Location, "attachment:"):
		parts := strings.Split(im.Location, ":")
		if len(parts) != 3 {
			return errors.New("invalid attachment")
		}
		pos, e1 := strconv.Atoi(parts[1])
		length, e2 := strconv.Atoi(parts[2])
		if e1 != nil || e2 != nil || pos < start || length <= 0 || length > imagelimit.MaxBytes-pos {
			return errors.New("invalid attachment range")
		}
		im.Offset, im.Length = pos, length
	case im.Location == "embedded":
		im.Text = im.Data.Text
		if im.Data.Compression != "" {
			im.Compression = im.Data.Compression
		}
		if im.Data.Subblocks != "" {
			im.Subblocks = im.Data.Subblocks
		}
		if im.Data.Checksum != "" {
			im.Checksum = im.Data.Checksum
		}
	case strings.HasPrefix(im.Location, "inline:"):
		im.Data.Encoding = strings.TrimPrefix(im.Location, "inline:")
	default:
		return errors.New("unsupported data location")
	}
	return nil
}

func props(pp []property) map[string]string {
	result := map[string]string{}
	for _, p := range pp {
		if p.ID == "" || p.Location != "" {
			continue
		}
		v := p.Value
		if v == "" {
			v = strings.TrimSpace(p.Text)
		}
		result[p.ID] = v
	}
	return result
}
func (d *Document) Info(i int) Info {
	im := &d.Images[i]
	v := Info{Index: i, Count: len(d.Images), ID: im.ID, SampleFormat: im.SampleFormat, ColorSpace: im.ColorSpace, Channels: im.Channels, ByteOrder: im.ByteOrder, PixelStorage: im.PixelStorage, Bounds: im.Bounds, Compression: im.Compression, Keywords: map[string][]string{}, Properties: props(im.Properties), FileProperties: props(d.Properties)}
	for _, k := range im.Cards {
		s := strings.TrimSpace(k.Value)
		if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
			s = strings.TrimRight(strings.ReplaceAll(s[1:len(s)-1], "''", "'"), " ")
		}
		v.Keywords[k.Name] = append(v.Keywords[k.Name], s)
	}
	return v
}
