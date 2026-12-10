package packet

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

const digestGraph = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:p="http://ns.adobe.com/photoshop/1.0/">`

func TestUpdateLegacyIPTCDigest(t *testing.T) {
	const old = "149603e6c03516362a8da23f624db945"
	const next = "22af645d1859cb5ca6da0c484f1f37ea"
	for _, tc := range []struct{ name, description, from, to string }{
		{"element", `<r:Description><!--preserve--><p:LegacyIPTCDigest>%</p:LegacyIPTCDigest></r:Description>`, strings.ToUpper(old), strings.ToUpper(next)},
		{"attribute", "<r:Description note=\"x='2'\"\n p:LegacyIPTCDigest  = '%' trailing='keep'/>", old, next},
		{"escaped-attribute", `<r:Description p:LegacyIPTCDigest='%' />`, "&#49;" + old[1:], next},
	} {
		t.Run(tc.name, func(t *testing.T) {
			template := "\xef\xbb\xbf" + digestGraph + tc.description + "<!--" + old + "--></r:RDF>\n"
			input := strings.Replace(template, "%", tc.from, 1)
			want := strings.Replace(template, "%", tc.to, 1)
			data := []byte(input)
			got, err := UpdateLegacyIPTCDigest(data, []byte("old"), []byte("new"), len(data))
			if err != nil || string(got) != want || string(data) != input {
				t.Fatalf("digest update = %q, err = %v, want %q and original input intact", got, err, want)
			}
		})
	}
}

func TestUpdateLegacyIPTCDigestAbsent(t *testing.T) {
	other := []byte(digestGraph + `<r:Description xmlns:q="urn:other" q:LegacyIPTCDigest="ignore"><LegacyIPTCDigest>ignore</LegacyIPTCDigest></r:Description></r:RDF>`)
	for _, data := range [][]byte{nil, other} {
		got, err := UpdateLegacyIPTCDigest(data, nil, []byte("new"), len(data))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("absent digest changed: %q, %v", got, err)
		}
	}
}

func TestUpdateLegacyIPTCDigestRefusesUnsafeEdit(t *testing.T) {
	const old = "149603e6c03516362a8da23f624db945"
	for _, tc := range []struct{ name, desc string }{
		{"mismatch", `<r:Description p:LegacyIPTCDigest="00000000000000000000000000000000"/>`},
		{"duplicate", `<r:Description p:LegacyIPTCDigest="` + old + `"><p:LegacyIPTCDigest>` + old + `</p:LegacyIPTCDigest></r:Description>`},
		{"qualified", `<r:Description><p:LegacyIPTCDigest xml:lang="en">` + old + `</p:LegacyIPTCDigest></r:Description>`},
		{"structured", `<r:Description><p:LegacyIPTCDigest><r:value>` + old + `</r:value></p:LegacyIPTCDigest></r:Description>`},
		{"typed subject", `<p:Image p:LegacyIPTCDigest="` + old + `"/>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(digestGraph + tc.desc + "</r:RDF>")
			if _, err := UpdateLegacyIPTCDigest(data, []byte("old"), nil, len(data)); !errors.Is(err, metadata.ErrUnsupported) {
				t.Fatalf("unsafe digest edit: %v", err)
			}
		})
	}
	data := []byte(digestGraph + "</r:RDF>")
	if _, err := UpdateLegacyIPTCDigest(data, nil, nil, len(data)-1); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("oversized packet: %v", err)
	}
}
