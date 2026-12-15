package webp_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/webp"
)

// These 3x2 images were encoded with Pillow/libwebp. The animation has two
// translucent frames with different colors, durations and a finite loop count.
const (
	lossy         = "UklGRjIAAABXRUJQVlA4ICYAAABwAQCdASoDAAIAAUAmJaACdAFAAAD++fl5f/+Wf/7Lf9lvCAAAAA=="
	losslessAlpha = "UklGRh4AAABXRUJQVlA4TBEAAAAvAkAAEAdQhpLVpWOBiOh/AAA="
	lossyAlpha    = "UklGRlQAAABXRUJQVlA4WAoAAAAQAAAAAgAAAQAAQUxQSAcAAAAAY2NjY2NjAFZQOCAmAAAAcAEAnQEqAwACAAFAJiWgAnQBQAAA/vn5eX//ln/+y3/ZbwgAAAA="
	animated      = "UklGRowAAABXRUJQVlA4WAoAAAASAAAAAgAAAQAAQU5JTQYAAAAAAAAAAgBBTk1GKgAAAAAAAAAAAAIAAAEAAEYAAAJWUDhMEQAAAC8CQAAQB1CGktWlY4GI6H8AAEFOTUYuAAAAAAAAAAAAAgAAAQAAWgAAAlZQOEwVAAAALwJAABAH0ORuKQQQAAVNkWNERP8DAA=="
)

func fixture(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func chunkBytes(kind string, data []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(data)))
	b = append(b, data...)
	if len(data)%2 != 0 {
		b = append(b, 0)
	}
	return b
}

func riff(chunks ...[]byte) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WEBP")
	for _, chunk := range chunks {
		b = append(b, chunk...)
	}
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	return b
}

// Keep the full encoding of each chunk, including padding, for comparison.
func chunksOf(t *testing.T, b []byte) [][]byte {
	t.Helper()
	if len(b) < 12 || int(binary.LittleEndian.Uint32(b[4:8])) != len(b)-8 {
		t.Fatal("incorrect RIFF size")
	}
	var chunks [][]byte
	for b = b[12:]; len(b) > 0; {
		if len(b) < 8 {
			t.Fatal("short chunk")
		}
		n := int(binary.LittleEndian.Uint32(b[4:8]))
		end := 8 + n + n%2
		if end > len(b) {
			t.Fatal("short payload")
		}
		chunks = append(chunks, b[:end])
		b = b[end:]
	}
	return chunks
}

func TestRegistryRoundTrip(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(webp.Adapter{}); err != nil {
		t.Fatal(err)
	}
	patch := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"東京 & Köln"}},
		{Op: metadata.Set, Field: metadata.Authors, Values: []string{"A", "B"}},
	}
	for _, tc := range []struct {
		name, image string
		flags       byte
	}{
		{"VP8", lossy, 0}, {"VP8L alpha", losslessAlpha, 16}, {"ALPH VP8", lossyAlpha, 16}, {"ANMF", animated, 18},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := fixture(t, tc.image)
			priv := chunkBytes("prIv", []byte{2, 3, 7})
			src = riff(src[12:], priv)
			var dst bytes.Buffer
			if err := r.Update(t.Context(), "webp", bytes.NewReader(src), &dst, nil); err != nil || !bytes.Equal(src, dst.Bytes()) {
				t.Fatal("empty patch", err)
			}
			dst.Reset()
			if err := r.Update(t.Context(), "webp", bytes.NewReader(src), &dst, patch); err != nil {
				t.Fatal(err)
			}
			got := chunksOf(t, dst.Bytes())
			if string(got[0][:4]) != "VP8X" || got[0][8] != tc.flags|4 {
				t.Fatalf("VP8X flags %x", got[0])
			}
			var wantUnchanged, haveUnchanged [][]byte
			for _, ch := range chunksOf(t, src) {
				if string(ch[:4]) != "VP8X" {
					wantUnchanged = append(wantUnchanged, ch)
				}
			}
			for _, ch := range got {
				if string(ch[:4]) != "VP8X" && string(ch[:4]) != "XMP " {
					haveUnchanged = append(haveUnchanged, ch)
				}
			}
			if !slices.EqualFunc(haveUnchanged, wantUnchanged, bytes.Equal) {
				t.Fatal("original chunks changed")
			}
			m, err := r.Read(t.Context(), "webp", bytes.NewReader(dst.Bytes()))
			if err != nil || m.Format != "webp" || m.Width != 3 || m.Height != 2 || !slices.Equal(m.Fields[metadata.Title], patch[0].Values) || !slices.Equal(m.Fields[metadata.Authors], patch[1].Values) {
				t.Fatal(m, err)
			}
		})
	}
}

func updated(t *testing.T, a webp.Adapter, src []byte, p metadata.Patch) []byte {
	t.Helper()
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &dst, p); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func TestConflictingPacketsAndEXIFPrefix(t *testing.T) {
	src := fixture(t, lossy)
	set := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"camera"}}}
	exif := chunksOf(t, updated(t, webp.Adapter{NewFieldStandard: "EXIF"}, src, set))
	set[0].Values = []string{"éditeur"}
	xmp := chunksOf(t, updated(t, webp.Adapter{}, src, set))
	header := bytes.Clone(exif[0])
	header[8] |= 4 | 32
	icc := chunkBytes("ICCP", []byte("opaque ICC"))
	for _, prefix := range []string{"", "Exif\x00\x00"} {
		exifData := exif[2][8 : 8+binary.LittleEndian.Uint32(exif[2][4:8])]
		input := riff(header, icc, exif[1], chunkBytes("EXIF", append([]byte(prefix), exifData...)), xmp[2])
		a := webp.Adapter{}
		m, err := a.Read(t.Context(), bytes.NewReader(input))
		if err != nil || !slices.Equal(m.Fields[metadata.Authors], set[0].Values) || len(m.Native) != 3 || len(m.Warnings) == 0 {
			t.Fatal(m, err)
		}
		if s := m.SourcesFor(metadata.Authors); len(s) != 2 || s[0].Standard != "XMP" || s[1].Standard != "EXIF" ||
			!s[0].Selected || s[1].Selected || s[1].Values[0] != "camera" || !slices.Contains(m.Conflicts, metadata.Authors) {
			t.Fatal(s, m.Conflicts)
		}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(input), &out, set); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatal("partial update of incompatible EXIF", err)
		}
		p := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"new"}}}
		result := chunksOf(t, updated(t, a, input, p))
		if !bytes.Equal(result[1], icc) || !bytes.Equal(result[2], exif[1]) || !bytes.HasPrefix(result[3][8:], []byte(prefix+"II")) {
			t.Fatal("ICC, pixel data or EXIF framing changed")
		}
		m, err = a.Read(t.Context(), bytes.NewReader(riff(result...)))
		if err != nil || !slices.Equal(m.Fields[metadata.Authors], p[0].Values) || len(m.Warnings) != 0 {
			t.Fatal(m, err)
		}
		removed := updated(t, a, riff(result...), metadata.Patch{{Op: metadata.Remove, Field: metadata.Authors}})
		m, err = a.Read(t.Context(), bytes.NewReader(removed))
		if err != nil || len(m.Fields) != 0 || len(m.Warnings) != 0 {
			t.Fatal(m, err)
		}
	}
}

func TestWebPPacketLargerThanJPEGSegment(t *testing.T) {
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{strings.Repeat("x", 70000)}}}
	for _, std := range []string{"XMP", "EXIF"} {
		a := webp.Adapter{NewFieldStandard: std}
		b := updated(t, a, fixture(t, lossy), p)
		m, err := a.Read(t.Context(), bytes.NewReader(b))
		if err != nil || !slices.Equal(m.Fields[metadata.Description], p[0].Values) {
			t.Fatal(std, err)
		}
	}
}

func TestCancelledCreationKeepsSimpleImage(t *testing.T) {
	src := fixture(t, losslessAlpha)
	for _, standard := range []string{"XMP", "EXIF"} {
		a := webp.Adapter{NewFieldStandard: standard}
		b := updated(t, a, src, metadata.Patch{{Op: metadata.Set, Field: metadata.Software, Values: []string{"PicSetGo"}}, {Op: metadata.Remove, Field: metadata.Software}})
		if !bytes.Equal(b, src) {
			t.Fatal("promoted a simple WebP for a canceled edit", standard)
		}
	}
}

func TestDuplicateAndUnknownMetadata(t *testing.T) {
	a := webp.Adapter{}
	title := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"first"}}}
	ch := chunksOf(t, updated(t, a, fixture(t, lossy), title))
	title[0].Values = []string{"second"}
	other := chunksOf(t, updated(t, a, fixture(t, lossy), title))
	duplicate, err := a.Read(t.Context(), bytes.NewReader(riff(ch[0], ch[1], ch[2], other[2])))
	if err != nil {
		t.Fatal(err)
	}
	if s := duplicate.SourcesFor(metadata.Title); len(s) != 2 || !s[0].Selected || s[1].Values[0] != "second" ||
		!slices.Equal(duplicate.Conflicts, []metadata.Field{metadata.Title}) {
		t.Fatal(s, duplicate.Conflicts)
	}
	title[0].Values = []string{"first"}
	// The second packet is opaque to first-packet readers.
	src := riff(ch[0], ch[1], ch[2], chunkBytes("XMP ", []byte("private duplicate")))
	src = append(src, 0xde, 0xad)
	m, err := a.Read(t.Context(), bytes.NewReader(src))
	if err != nil || len(m.Native) != 2 || len(m.Warnings) == 0 || !slices.Equal(m.Fields[metadata.Title], title[0].Values) {
		t.Fatal(m, err)
	}
	if got := updated(t, a, src, nil); !bytes.Equal(got, src) {
		t.Fatal("empty patch changed a duplicate or trailer")
	}
	var dst bytes.Buffer
	remove := metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &dst, remove); !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatal(err)
	}
}

func TestWebPOrderedPatchValidationAndTrailer(t *testing.T) {
	src := fixture(t, animated)
	trailer := []byte{0xfa, 0x71}
	src = append(src, trailer...)
	a := webp.Adapter{}
	p := metadata.Patch{{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"discard"}}, {Op: metadata.Remove, Field: metadata.Keywords}, {Op: metadata.Add, Field: metadata.Keywords, Values: []string{"", "", "Ω"}}}
	out := updated(t, a, src, p)
	riffEnd := int(binary.LittleEndian.Uint32(out[4:8])) + 8
	if !bytes.Equal(out[riffEnd:], trailer) {
		t.Fatal("trailing bytes changed")
	}
	m, err := a.Read(t.Context(), bytes.NewReader(out))
	if err != nil || !slices.Equal(m.Fields[metadata.Keywords], p[2].Values) {
		t.Fatal(m, err)
	}
	idx := 0
	var dst bytes.Buffer
	for _, tc := range []struct {
		edit metadata.Change
		want error
	}{
		{metadata.Change{Op: metadata.Set, Field: metadata.Title, Values: []string{"bad\x01"}}, metadata.ErrInvalidPatch},
		{metadata.Change{Op: metadata.Set, Field: metadata.Title, Frame: &idx, Values: []string{"local"}}, metadata.ErrUnsupported},
		{metadata.Change{Op: metadata.Add, Field: metadata.Comments, Values: []string{"comment"}}, metadata.ErrUnsupported},
	} {
		if err := a.Rewrite(t.Context(), bytes.NewReader(src), &dst, metadata.Patch{tc.edit}); !errors.Is(err, tc.want) || dst.Len() != 0 {
			t.Fatal(tc.edit, err)
		}
	}
}

func FuzzWebPNoop(f *testing.F) {
	for _, encoded := range []string{lossy, losslessAlpha, lossyAlpha, animated} {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 1<<20 {
			t.Skip()
		}
		a := webp.Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(input)); err != nil {
			return
		}
		if out := updated(t, a, input, nil); !bytes.Equal(out, input) {
			t.Fatal("empty patch changed bytes")
		}
	})
}

func TestLossyStillWithMissingAlphaChunk(t *testing.T) {
	chunks := chunksOf(t, fixture(t, lossyAlpha))
	src := riff(chunks[0], chunks[2])
	var dst bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"test"}}}
	if err := (webp.Adapter{}).Rewrite(t.Context(), bytes.NewReader(src), &dst, patch); err == nil || dst.Len() != 0 {
		t.Fatal("rewrote a VP8 image missing its declared alpha channel", err)
	}
}

func TestPreserveWideXMP(t *testing.T) {
	header := []byte{4, 0, 0, 0, 2, 0, 0, 1, 0, 0}
	const xmlPacket = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"/>`
	for _, tc := range []struct {
		bom   []byte
		width int
		order binary.ByteOrder
	}{
		{[]byte{0xff, 0xfe}, 2, binary.LittleEndian}, {[]byte{0xfe, 0xff}, 2, binary.BigEndian},
		{[]byte{0xff, 0xfe, 0, 0}, 4, binary.LittleEndian}, {[]byte{0, 0, 0xfe, 0xff}, 4, binary.BigEndian},
	} {
		payload := bytes.Clone(tc.bom)
		for _, c := range xmlPacket {
			if tc.width == 2 {
				var b [2]byte
				tc.order.PutUint16(b[:], uint16(c))
				payload = append(payload, b[:]...)
			} else {
				var b [4]byte
				tc.order.PutUint32(b[:], uint32(c))
				payload = append(payload, b[:]...)
			}
		}
		input := riff(chunkBytes("VP8X", header), fixture(t, lossy)[12:], chunkBytes("XMP ", payload))
		a := webp.Adapter{}
		m, err := a.Read(t.Context(), bytes.NewReader(input))
		if err != nil || len(m.Native) != 1 || !bytes.Equal(m.Native[0].Data, payload) || len(m.Warnings) == 0 {
			t.Fatal(m, err)
		}
		if b := updated(t, a, input, nil); !bytes.Equal(b, input) {
			t.Fatal("opaque XMP changed")
		}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(input), &dst, metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"title"}}}); !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
			t.Fatal(err)
		}
	}
}

func TestSanitizeRepeatedAnimationPackets(t *testing.T) {
	base := fixture(t, animated)
	ch := chunksOf(t, bytes.Clone(base))
	ch[0][8] |= 4
	x := chunkBytes("XMP ", []byte(`<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><r:Description xmlns:x="urn:x" x:GPSLongitude="secret" x:Title="keep"/></r:RDF>`))
	input := riff(append(ch, x, x)...)
	var r metadata.Registry
	if err := r.Register(webp.Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []metadata.Privacy{metadata.RemoveGPS, metadata.StripMetadata} {
		var out bytes.Buffer
		if err := r.Sanitize(t.Context(), "webp", bytes.NewReader(input), &out, p); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out.Bytes(), []byte("secret")) || p == metadata.RemoveGPS && bytes.Count(out.Bytes(), []byte("keep")) != 2 || p == metadata.StripMetadata && !bytes.Equal(out.Bytes(), base) {
			t.Fatal("WebP privacy")
		}
		if _, err := r.Read(t.Context(), "webp", &out); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTechnicalWebP(t *testing.T) {
	for _, tc := range []struct {
		data, compression string
		alpha             bool
	}{
		{lossy, "VP8", false}, {lossyAlpha, "VP8", true}, {losslessAlpha, "VP8L", true}, {animated, "VP8L", true},
	} {
		m, err := (webp.Adapter{}).Read(t.Context(), bytes.NewReader(fixture(t, tc.data)))
		if err != nil || m.Technical == nil {
			t.Fatal(m, err)
		}
		raw, _ := json.Marshal(m.Technical)
		var fields map[string]any
		if json.Unmarshal(raw, &fields) != nil || fields["compression"] != tc.compression || fields["hasAlpha"] != tc.alpha || fields["lossless"] != (tc.compression == "VP8L") {
			t.Fatal(string(raw))
		}
	}
}

func TestAnimationTiming(t *testing.T) {
	src := fixture(t, animated)
	a := webp.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(src))
	if err != nil || m.Animation == nil || m.Animation.Duration != 160 || *m.Animation.LoopCount != 2 || m.Animation.BlendModes[0] != "source" {
		t.Fatal(m, err)
	}
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Set, Field: "loopCount", Values: []string{"0"}}, {Op: metadata.Set, Frame: new(1), Field: "frameDuration", Values: []string{"300"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(src)
	want[bytes.Index(src, []byte("ANIM"))+12] = 0
	i := bytes.LastIndex(src, []byte("ANMF")) + 20
	want[i], want[i+1] = 44, 1
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("changed frame bitstream")
	}
	m, err = a.Read(t.Context(), &out)
	if err != nil || m.Animation.Duration != 370 || m.Animation.LoopMode != "infinite" {
		t.Fatal(m, err)
	}
	if err := a.Rewrite(t.Context(), bytes.NewReader(fixture(t, lossy)), &out, p); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}
