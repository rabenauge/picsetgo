package ultrahdr

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	xmpHeader = "http://ns.adobe.com/xap/1.0/\x00"
	GainNS    = "http://ns.adobe.com/hdr-gain-map/1.0/"
	itemNS    = "http://ns.google.com/photos/1.0/container/item/"
)

type packet struct {
	fields map[string][]string
	// Relative to the end of the primary JPEG, including preceding item padding.
	skip, size int
}

// Read namespace-qualified attributes, simple properties and RDF sequences.
// The packet is bounded by the APP1 segment size.
func parseXMP(b []byte) *packet {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimRight(b, "\x00")))
	p := &packet{fields: make(map[string][]string)}
	var key string
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch v := token.(type) {
		case xml.StartElement:
			if v.Name.Space == GainNS {
				key = v.Name.Local
			}
			var semantic, mime, length, padding string
			for _, a := range v.Attr {
				switch a.Name.Space {
				case GainNS:
					p.fields[a.Name.Local] = []string{strings.TrimSpace(a.Value)}
				case itemNS:
					switch a.Name.Local {
					case "Semantic":
						semantic = a.Value
					case "Mime":
						mime = a.Value
					case "Length":
						length = a.Value
					case "Padding":
						padding = a.Value
					}
				}
			}
			if semantic != "" && p.size == 0 {
				n, ok := itemBytes(length)
				pad, valid := itemBytes(padding)
				if !ok || !valid || p.skip > math.MaxInt-n-pad {
					return nil
				}
				if semantic == "GainMap" {
					if n == 0 || mime != "image/jpeg" {
						return nil
					}
					p.size = n
				} else {
					p.skip += n + pad
				}
			}
		case xml.CharData:
			if s := strings.TrimSpace(string(v)); key != "" && s != "" {
				p.fields[key] = append(p.fields[key], s)
			}
		case xml.EndElement:
			if v.Name.Space == GainNS {
				key = ""
			}
		}
	}
	if v := p.fields["Version"]; len(v) != 1 || v[0] != "1.0" {
		return nil
	}
	return p
}

func itemBytes(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseUint(s, 10, 30)
	return int(n), err == nil
}

func (p *packet) parameters() *metadata.GainMapMetadata {
	m := &metadata.GainMapMetadata{Standard: "XMP", Version: "1.0", UseBaseColorSpace: true}
	if v := p.fields["BaseRenditionIsHDR"]; len(v) > 0 {
		hdr, err := strconv.ParseBool(strings.ToLower(v[0]))
		if err != nil || len(v) != 1 {
			return nil
		}
		m.BaseRenditionIsHDR = hdr
	}
	m.GainMapMin = p.values("GainMapMin", 0)
	m.GainMapMax = p.values("GainMapMax", math.NaN())
	m.Gamma = p.values("Gamma", 1)
	m.OffsetSDR = p.values("OffsetSDR", 1.0/64)
	m.OffsetHDR = p.values("OffsetHDR", 1.0/64)
	m.HDRCapacityMin = p.scalar("HDRCapacityMin", 0)
	m.HDRCapacityMax = p.scalar("HDRCapacityMax", math.NaN())
	for _, v := range [][3]float64{m.GainMapMin, m.GainMapMax, m.Gamma, m.OffsetSDR, m.OffsetHDR} {
		for _, c := range v {
			if math.IsNaN(c) {
				return nil
			}
		}
	}
	if math.IsNaN(m.HDRCapacityMin) || math.IsNaN(m.HDRCapacityMax) {
		return nil
	}
	return m
}

func number(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(v, 0) {
		return math.NaN()
	}
	return v
}

func (p *packet) scalar(key string, fallback float64) float64 {
	switch v := p.fields[key]; len(v) {
	case 0:
		return fallback
	case 1:
		return number(v[0])
	default:
		return math.NaN()
	}
}

func (p *packet) values(key string, fallback float64) [3]float64 {
	if v := p.fields[key]; len(v) == 3 {
		return [3]float64{number(v[0]), number(v[1]), number(v[2])}
	}
	v := p.scalar(key, fallback)
	return [3]float64{v, v, v}
}
