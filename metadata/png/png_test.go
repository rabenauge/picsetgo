package png

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	stdpng "image/png"
	"reflect"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func chunk(kind string, data []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, kind...)
	b = append(b, data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func compressed(t testing.TB, data []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func header() []byte {
	return chunk("IHDR", []byte{0, 0, 0, 1, 0, 0, 0, 1, 8, 2, 0, 0, 0})
}

func pngFile(chunks ...[]byte) []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), bytes.Join(chunks, nil)...)
}

func TestReadEditPNG(t *testing.T) {
	var reg metadata.Registry
	if err := reg.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	title := chunk("tEXt", []byte("Title\x00caf\xe9"))
	translated := chunk("iTXt", []byte("Title\x00\x00\x00de\x00Titel\x00Übersetzung"))
	comment := chunk("zTXt", append([]byte("Comment\x00\x00"), compressed(t, []byte("gr\xfc\xdfe"))...))
	author := chunk("iTXt", append([]byte("Author\x00\x01\x00\x00\x00"), compressed(t, []byte("李"))...))
	unknown := chunk("tEXt", []byte("Unmapped\x00test"))
	private := chunk("vpAg", []byte{1, 2, 3})
	pixels := compressed(t, []byte{0, 255, 1, 2})
	first, second := chunk("IDAT", pixels[:4]), chunk("IDAT", pixels[4:])
	actl := chunk("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})
	frame := []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0}
	control1 := chunk("fcTL", frame)
	frame[3] = 1
	control2 := chunk("fcTL", frame)
	fdat := chunk("fdAT", append([]byte{0, 0, 0, 2}, pixels...))
	end := chunk("IEND", nil)
	input := pngFile(header(), actl, title, translated, comment, author, unknown, private, control1, first, second, control2, fdat, end)
	m, err := reg.Read(t.Context(), "png", bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	want := metadata.Fields{metadata.Title: {"café"}, metadata.Comments: {"grüße"}, metadata.Authors: {"李"}}
	if m.Width != 1 || m.Height != 1 || !reflect.DeepEqual(m.Fields, want) || len(m.Native) != 5 {
		t.Fatalf("%+v", m)
	}
	if !bytes.Equal(m.Native[1].Data, translated[8:len(translated)-4]) {
		t.Fatal("localized native payload lost")
	}
	var out bytes.Buffer
	if err := reg.Update(t.Context(), "png", bytes.NewReader(input), &out, nil); err != nil || !bytes.Equal(out.Bytes(), input) {
		t.Fatalf("no-op: %v", err)
	}
	out.Reset()
	p := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"", "東京"}},
		{Op: metadata.Add, Field: metadata.Authors, Values: []string{"Zoë"}},
		{Op: metadata.Remove, Field: metadata.Comments},
	}
	if err := reg.Update(t.Context(), "png", bytes.NewReader(input), &out, p); err != nil {
		t.Fatal(err)
	}
	preserved := pngFile(header(), actl, translated, author, unknown, private, control1, first, second, control2, fdat)
	if !bytes.HasPrefix(out.Bytes(), preserved) {
		t.Fatal("untargeted PNG/APNG chunks changed or moved")
	}
	if _, err := stdpng.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatal(err)
	}
	got, err := reg.Read(t.Context(), "png", bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	want = metadata.Fields{metadata.Title: {"", "東京"}, metadata.Authors: {"李", "Zoë"}}
	if !reflect.DeepEqual(want, got.Fields) {
		t.Fatalf("want %v, got %v", want, got.Fields)
	}
}

func TestBadInputsProduceNoOutput(t *testing.T) {
	goodData := chunk("IDAT", compressed(t, []byte{0, 1, 2, 3}))
	badCRC := slices.Clone(goodData)
	badCRC[len(badCRC)-1] ^= 1
	end := chunk("IEND", nil)
	cases := map[string][][]byte{
		"truncated":             {header(), goodData, end[:8]},
		"missing IEND":          {header(), goodData},
		"bad CRC":               {header(), badCRC, end},
		"missing IDAT":          {header(), end},
		"empty image stream":    {header(), chunk("IDAT", nil), end},
		"duplicate IHDR":        {header(), header(), goodData, end},
		"trailing":              {header(), goodData, end, {1}},
		"misordered IDAT":       {header(), goodData, chunk("tEXt", []byte("a\x00")), goodData, end},
		"oversize length":       {header(), {0xff, 0xff, 0xff, 0xff, 'I', 'D', 'A', 'T', 0, 0, 0, 0}},
		"bad utf8":              {header(), chunk("iTXt", []byte("Title\x00\x00\x00\x00\x00\xff")), goodData, end},
		"truncated compression": {header(), chunk("zTXt", []byte("Title\x00\x00xyz")), goodData, end},
		"missing keyword":       {header(), chunk("tEXt", []byte("Title")), goodData, end},
	}
	for name, chunks := range cases {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(pngFile(chunks...)), &out, nil); err == nil || out.Len() != 0 {
				t.Fatal(err, out.Len())
			}
		})
	}
}

func TestRejectInvalidTextAndBudget(t *testing.T) {
	a := Adapter{}
	for _, values := range [][]string{{"a\x00b"}, make([]string, 16385)} {
		if err := a.ValidatePatch(metadata.Patch{{Op: metadata.Add, Field: metadata.Authors, Values: values}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Fatalf("invalid patch: %v", err)
		}
	}
	tooLarge := string(bytes.Repeat([]byte("x"), maxTextBytes))
	if err := a.ValidatePatch(metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{tooLarge}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Fatalf("missing iTXt overhead: %v", err)
	}
	value := bytes.Repeat([]byte("x"), 9<<20)
	big := chunk("zTXt", append([]byte("Comment\x00\x00"), compressed(t, value)...))
	idat := chunk("IDAT", compressed(t, []byte{0, 1, 2, 3}))
	end := chunk("IEND", nil)
	if _, err := a.Read(t.Context(), bytes.NewReader(pngFile(header(), big, big, idat, end))); err == nil {
		t.Fatal("aggregate inflation accepted")
	}
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Add, Field: metadata.Title, Values: []string{string(value)}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(pngFile(header(), big, idat, end)), &out, p); err == nil || out.Len() != 0 {
		t.Fatal("oversized result", err)
	}
}

// Keep framing and CRCs valid so mutations exercise the text parser itself.
func FuzzTextRoundTrip(f *testing.F) {
	pixels := chunk("IDAT", compressed(f, []byte{0, 1, 2, 3}))
	end := chunk("IEND", nil)
	f.Add(uint8(0), []byte("Comment\x00caf\xe9"))
	f.Add(uint8(1), append([]byte("Title\x00\x00"), compressed(f, []byte("compressed"))...))
	f.Add(uint8(2), []byte("Title\x00\x00\x00el\x00\x00κείμενο"))
	f.Fuzz(func(t *testing.T, selector uint8, payload []byte) {
		kind := [...]string{"tEXt", "zTXt", "iTXt"}[selector%3]
		source := pngFile(header(), chunk(kind, payload), pixels, end)
		a := Adapter{}
		_, readErr := a.Read(t.Context(), bytes.NewReader(source))
		var output bytes.Buffer
		err := a.Rewrite(t.Context(), bytes.NewReader(source), &output, nil)
		if (err == nil) != (readErr == nil) {
			t.Fatalf("Read %v, Rewrite %v", readErr, err)
		}
		if err == nil && !bytes.Equal(source, output.Bytes()) {
			t.Fatal("no-op changed accepted input")
		}
		if err != nil && output.Len() != 0 {
			t.Fatal("wrote an invalid source")
		}
	})
}

func TestPhysicalDimensions(t *testing.T) {
	a := Adapter{}
	pixels := chunk("IDAT", compressed(t, []byte{0, 255, 1, 2}))
	end := chunk("IEND", nil)
	input := pngFile(header(), pixels, end)
	for _, tc := range []struct {
		field metadata.Field
		value string
		data  []byte
	}{
		{"pixelAspectRatio", "10:11", []byte{0, 0, 0, 11, 0, 0, 0, 10, 0}},
		{"pixelsPerMeter", "3000:6000", []byte{0, 0, 11, 184, 0, 0, 23, 112, 1}},
	} {
		var buf bytes.Buffer
		change := metadata.Change{Op: metadata.Set, Field: tc.field, Values: []string{tc.value}}
		if err := a.Rewrite(t.Context(), bytes.NewReader(input), &buf, metadata.Patch{change}); err != nil {
			t.Fatal(err)
		}
		expected := pngFile(header(), chunk("pHYs", tc.data), pixels, end)
		if !bytes.Equal(buf.Bytes(), expected) {
			t.Fatalf("unexpected PNG %x", buf.Bytes())
		}
		m, err := a.Read(t.Context(), bytes.NewReader(expected))
		if err != nil || !slices.Equal(m.Fields[tc.field], []string{tc.value}) {
			t.Fatalf("roundtrip: %+v %v", m, err)
		}
		buf.Reset()
		if err := a.Rewrite(t.Context(), bytes.NewReader(expected), &buf, metadata.Patch{{Op: metadata.Remove, Field: tc.field}}); err != nil || !bytes.Equal(buf.Bytes(), input) {
			t.Fatalf("remove: %v", err)
		}
	}
}

func TestPrivacyTextAndXMP(t *testing.T) {
	pixels := chunk("IDAT", compressed(t, []byte{0, 255, 1, 2}))
	end := chunk("IEND", nil)
	title := chunk("tEXt", []byte("Title\x00coast"))
	note := chunk("iTXt", []byte("Comment\x00\x00\x00de\x00Notiz\x00secret"))
	xmp := []byte(`<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><r:Description xmlns:q="urn:q" q:GPSLongitude="secret" q:Title="keep"/></r:RDF>`)
	embedded := chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x01\x00\x00\x00"), compressed(t, xmp)...))
	data := pngFile(header(), title, embedded, pixels, note, end)
	var r metadata.Registry
	if err := r.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []metadata.Privacy{metadata.RemoveGPS | metadata.RemoveComments, metadata.StripMetadata} {
		var out bytes.Buffer
		if err := r.Sanitize(t.Context(), "png", bytes.NewReader(data), &out, p); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Read(t.Context(), "png", bytes.NewReader(out.Bytes())); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(out.Bytes(), pixels) || bytes.Contains(out.Bytes(), []byte("secret")) || bytes.Contains(out.Bytes(), embedded) {
			t.Fatal("PNG privacy")
		}
		if p == metadata.StripMetadata && !bytes.Equal(out.Bytes(), pngFile(header(), pixels, end)) {
			t.Fatal("strip")
		}
		if p != metadata.StripMetadata && (!bytes.Contains(out.Bytes(), title) || !bytes.Contains(out.Bytes(), []byte("keep"))) {
			t.Fatal("lost unrelated text")
		}
	}
}

func TestPhotoPNGPackets(t *testing.T) {
	change := metadata.Change{Field: metadata.GPSLongitude, Op: metadata.Set, Values: []string{"-17.5"}}
	exif, err := packet.RewriteEXIF(nil, metadata.Patch{change}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := packet.RewriteXMP(nil, metadata.Patch{change}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	idat := chunk("IDAT", compressed(t, []byte{0, 15, 30, 45}))
	src := pngFile(header(), chunk("eXIf", exif), chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x01\x00\x00\x00"), compressed(t, xmp)...)), idat, chunk("IEND", nil))
	a := Adapter{}
	change.Values = []string{"22.5"}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, metadata.Patch{change}); err != nil {
		t.Fatal(err)
	}
	doc, err := parse(t.Context(), out.Bytes(), true)
	if err != nil || len(doc.packets) != 2 || !bytes.Contains(out.Bytes(), idat) {
		t.Fatal(doc, err)
	}
	for _, pkt := range doc.packets {
		if !slices.Equal(pkt.source().Fields[metadata.GPSLongitude], change.Values) {
			t.Fatal(pkt.standard)
		}
	}
}

func TestGammaPreservesImageAndChecksColorDeclarations(t *testing.T) {
	a := Adapter{}
	palette := chunk("PLTE", []byte{1, 2, 3})
	pixels := chunk("IDAT", compressed(t, []byte{0, 255, 1, 2}))
	end := chunk("IEND", nil)
	input := pngFile(header(), palette, pixels, end)
	gamma := chunk("gAMA", []byte{0, 0, 0xb1, 0x8f})
	var out bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: "gamma", Values: []string{"0.45455"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(input), &out, patch); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), pngFile(header(), gamma, palette, pixels, end)) {
		t.Fatal("wrong gAMA value, CRC or position")
	}
	m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
	if err != nil || !slices.Equal(m.Fields["gamma"], []string{"0.45455"}) || m.Technical.Gamma == nil || *m.Technical.Gamma != 0.45455 {
		t.Fatal(m, err)
	}
	var removed bytes.Buffer
	if err = a.Rewrite(t.Context(), &out, &removed, metadata.Patch{{Op: metadata.Remove, Field: "gamma"}}); err != nil || !bytes.Equal(removed.Bytes(), input) {
		t.Fatal(err)
	}
	for _, value := range []string{"0", "-1", "NaN", "0.000001", "21474.83648"} {
		if err := a.ValidatePatch(metadata.Patch{{Op: metadata.Set, Field: "gamma", Values: []string{value}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Error(value, err)
		}
	}
	for _, raw := range [][]byte{pngFile(header(), gamma, gamma, pixels, end), pngFile(header(), palette, gamma, pixels, end), pngFile(header(), chunk("gAMA", make([]byte, 4)), pixels, end), pngFile(header(), chunk("sRGB", []byte{0}), pixels, end)} {
		out.Reset()
		if err = a.Rewrite(t.Context(), bytes.NewReader(raw), &out, metadata.Patch{{Op: metadata.Set, Field: "gamma", Values: []string{"1"}}}); err == nil || out.Len() != 0 {
			t.Error("accepted invalid or conflicting gamma")
		}
	}
}

func TestTextAlsoInXMP(t *testing.T) {
	a := Adapter{}
	xmp, err := packet.RewriteXMP(nil, metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"embedded"}}, {Op: metadata.Set, Field: metadata.Authors, Values: []string{"A"}}}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	idat := chunk("IDAT", compressed(t, []byte{0, 15, 30, 45}))
	src := pngFile(header(), chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), xmp...)), chunk("tEXt", []byte("Title\x00preferred")), idat, chunk("IEND", nil))
	m, err := a.Read(t.Context(), bytes.NewReader(src))
	if err != nil || len(m.Warnings) == 0 || !slices.Equal(m.Fields[metadata.Title], []string{"preferred"}) || !slices.Equal(m.Fields[metadata.Authors], []string{"A"}) {
		t.Fatal(m, err)
	}
	if s := m.SourcesFor(metadata.Title); len(s) != 2 || !s[0].Selected || s[0].Standard != "PNG" || s[1].Standard != "XMP" ||
		s[1].Values[0] != "embedded" || s[1].NativeIndex == nil || *s[1].NativeIndex != 0 || !slices.Equal(m.Conflicts, []metadata.Field{metadata.Title}) {
		t.Fatal(s, m.Conflicts)
	}
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}, {Op: metadata.Add, Field: metadata.Authors, Values: []string{"B"}}}
	if err = a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), idat) || bytes.Contains(out.Bytes(), []byte("embedded")) {
		t.Fatal("stale title or changed image")
	}
	m, err = a.Read(t.Context(), &out)
	if err != nil || len(m.Warnings) > 0 || len(m.Fields[metadata.Title]) != 0 || !slices.Equal(m.Fields[metadata.Authors], []string{"A", "B"}) {
		t.Fatal(m, err)
	}
}

func TestNativeSRGBAndStraightAlpha(t *testing.T) {
	raw := pngFile(chunk("IHDR", []byte{0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0}), chunk("sRGB", []byte{0}), chunk("IDAT", compressed(t, []byte{0, 0, 0, 0, 0})), chunk("IEND", nil))
	m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(raw))
	if err != nil || m.Technical.ColorSpace != 1 || m.Technical.AlphaMode != "Straight" {
		t.Fatal(m, err)
	}
	var dst bytes.Buffer
	if err = (Adapter{}).Rewrite(t.Context(), bytes.NewReader(raw), &dst, metadata.Patch{{Op: metadata.Set, Field: metadata.ColorSpace, Values: []string{"65535"}}}); !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatal("conflicting sRGB", err)
	}
}

func TestAPNGTimingAndSequence(t *testing.T) {
	actl := chunk("acTL", []byte{0, 0, 0, 1, 0, 0, 0, 2})
	frame := []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0, 0, 1, 1}
	img := compressed(t, []byte{0, 1, 2, 3})
	idat := chunk("IDAT", img)
	fd := chunk("fdAT", append([]byte{0, 0, 0, 1}, img...))
	build := func(f []byte) []byte { return pngFile(header(), actl, idat, chunk("fcTL", f), fd, chunk("IEND", nil)) }
	src := build(frame)
	a := Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(src))
	if err != nil || m.Animation == nil || m.Animation.Duration != 50 || m.Animation.FrameCount != 1 || m.Animation.BlendModes[0] != "over" || m.Animation.DisposalMethods[0] != "background" {
		t.Fatal(m, err)
	}
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Set, Field: "loopCount", Values: []string{"0"}}, {Op: metadata.Set, Frame: new(0), Field: "frameDuration", Values: []string{"1/60s"}}, {Op: metadata.Set, Field: metadata.Title, Values: []string{"test"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), fd) || !bytes.Contains(out.Bytes(), idat) {
		t.Fatal("replaced compressed pixels")
	}
	m, err = a.Read(t.Context(), &out)
	if err != nil || *m.Animation.LoopCount != 0 || m.Animation.FrameDurations[0] != 1000.0/60 || m.Fields[metadata.Title][0] != "test" {
		t.Fatal(m, err)
	}
	for _, i := range []int{3, 15, 24, 25} {
		bad := bytes.Clone(frame)
		bad[i] = 3
		if err := a.Rewrite(t.Context(), bytes.NewReader(build(bad)), &out, p); err == nil || out.Len() != 0 {
			t.Fatal(i, err)
		}
	}
}

func TestAPNGIncludedFirstFrame(t *testing.T) {
	pixels := compressed(t, []byte{0, 255, 1, 2})
	actl := chunk("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})
	h := []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 10, 0, 0}
	first := chunk("fcTL", h)
	h[3], h[21], h[25] = 1, 2, 1
	second := chunk("fcTL", h)
	src := pngFile(header(), actl, chunk("bKGD", []byte{0, 1, 0, 2, 0, 3}), first, chunk("IDAT", pixels), second, chunk("fdAT", append([]byte{0, 0, 0, 2}, pixels...)), chunk("IEND", nil))
	a := Adapter{}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, metadata.Patch{{Frame: new(1), Op: metadata.Set, Field: "frameDuration", Values: []string{"125"}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), first) {
		t.Fatal("untargeted frame control changed")
	}
	m, err := a.Read(t.Context(), &out)
	if err != nil || m.Animation == nil || m.Animation.FrameCount != 2 || m.Animation.Duration != 225 || m.Animation.BackgroundColor != "#010203ff" {
		t.Fatal(m, err)
	}
}

func TestPNGCommentAndLicenseCopies(t *testing.T) {
	a := Adapter{}
	ctx := t.Context()
	idat := chunk("IDAT", compressed(t, []byte{0, 15, 30, 45}))
	png := func(blocks ...[]byte) []byte {
		return pngFile(append(append([][]byte{header()}, blocks...), idat, chunk("IEND", nil))...)
	}
	read := func(b []byte) *metadata.Metadata {
		m, err := a.Read(ctx, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	patch := metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"新しい"}}, {Field: metadata.LicenseURL, Op: metadata.Set, Values: []string{"https://example.net/?a=1&b=2"}}}
	xmp, err := packet.RewriteXMP(nil, metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"private-xmp"}}, {Field: metadata.LicenseURL, Op: metadata.Set, Values: []string{"https://xmp.invalid"}}}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	exif, err := packet.RewriteEXIF(nil, metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"private-exif"}}}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	src := png(chunk("tEXt", []byte("Comment\x00private-text")), chunk("zTXt", append([]byte("LicenseURL\x00\x00"), compressed(t, []byte("https://text.invalid"))...)), chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), xmp...)), chunk("eXIf", exif))
	m := read(src)
	if len(m.SourcesFor(metadata.Comments)) != 3 || len(m.SourcesFor(metadata.LicenseURL)) != 2 || m.Rights == nil || m.Rights.LicenseURL != "https://text.invalid" || !slices.Equal(m.Conflicts, []metadata.Field{metadata.Comments, metadata.LicenseURL}) {
		t.Fatal(m.FieldSources, m.Conflicts)
	}
	var out bytes.Buffer
	if err := a.Rewrite(ctx, bytes.NewReader(src), &out, patch); err != nil {
		t.Fatal(err)
	}
	m = read(out.Bytes())
	if !bytes.Contains(out.Bytes(), idat) || len(m.Conflicts) > 0 || len(m.FieldSources[metadata.Comments]) != 3 || len(m.FieldSources[metadata.LicenseURL]) != 2 || m.Rights.LicenseURL != patch[1].Values[0] || m.Fields[metadata.Comments][0] != "新しい" {
		t.Fatal(m.FieldSources, m.Conflicts)
	}
	for _, p := range []metadata.Privacy{metadata.RemoveComments, metadata.RemovePersonalData} {
		var clean bytes.Buffer
		if err := a.Sanitize(ctx, bytes.NewReader(src), &clean, p); err != nil {
			t.Fatal(err)
		}
		m = read(clean.Bytes())
		if bytes.Contains(clean.Bytes(), []byte("private-")) || len(m.SourcesFor(metadata.Comments)) != 0 || (p == metadata.RemoveComments) != (len(m.SourcesFor(metadata.LicenseURL)) == 2) || !bytes.Contains(clean.Bytes(), idat) {
			t.Fatal(m.FieldSources)
		}
	}
	out.Reset()
	if err := a.Rewrite(ctx, bytes.NewReader(src), &out, metadata.Patch{{Field: metadata.LicenseURL, Op: metadata.Remove}, {Field: metadata.Comments, Op: metadata.Remove}}); err != nil || len(read(out.Bytes()).Fields) != 0 {
		t.Fatal(err)
	}
	out.Reset()
	if err := a.Rewrite(ctx, bytes.NewReader(png()), &out, patch[1:]); err != nil || !bytes.Contains(out.Bytes(), []byte("iTXtLicenseURL\x00")) || !bytes.Contains(out.Bytes(), []byte("WebStatement")) {
		t.Fatal("new PNG license missing", err)
	}
}
func TestRepeatedPNGLicenseIsScalar(t *testing.T) {
	src := pngFile(header(), chunk("tEXt", []byte("LicenseURL\x00first")), chunk("tEXt", []byte("LicenseURL\x00second")), chunk("IDAT", compressed(t, []byte{0, 15, 30, 45})), chunk("IEND", nil))
	m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(src))
	if err != nil || !slices.Equal(m.Fields[metadata.LicenseURL], []string{"first"}) || len(m.SourcesFor(metadata.LicenseURL)) != 2 || !slices.Equal(m.Conflicts, []metadata.Field{metadata.LicenseURL}) {
		t.Fatal(m, err)
	}
}

func TestPNGCommentCannotShadowOpaquePacket(t *testing.T) {
	src := pngFile(header(), chunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<malformed")), chunk("IDAT", compressed(t, []byte{0, 15, 30, 45})), chunk("IEND", nil))
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Comments, Values: []string{"new"}}}
	if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(src), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatal("partial comment update", err)
	}
}

func TestColorDeclarations(t *testing.T) {
	var xy []byte
	for _, v := range []uint32{31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000} {
		xy = binary.BigEndian.AppendUint32(xy, v)
	}
	for _, decl := range [][]byte{chunk("cHRM", xy), chunk("cICP", []byte{9, 16, 0, 1}), chunk("sRGB", []byte{0})} {
		src := pngFile(header(), decl, chunk("IDAT", compressed(t, []byte{0, 255, 1, 2})), chunk("IEND", nil))
		m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(src))
		if err != nil || m.Color == nil || m.Color.WhitePoint == nil || m.Color.WhitePoint.X != 0.3127 {
			t.Fatal(m, err)
		}
		if string(decl[4:8]) == "cICP" && (m.Color.TransferFunction != "PQ" || m.Color.Chromaticities.Red.X != 0.708) {
			t.Fatal(m.Color)
		}
		if string(decl[4:8]) == "sRGB" && (m.Color.RenderingIntent == nil || *m.Color.RenderingIntent != 0) {
			t.Fatal(m.Color)
		}
	}
}

func TestHDRChunks(t *testing.T) {
	var display []byte
	for _, v := range []uint16{34000, 16000, 13250, 34500, 7500, 3000, 15635, 16450} {
		display = binary.BigEndian.AppendUint16(display, v)
	}
	display = binary.BigEndian.AppendUint32(display, 10000000)
	display = binary.BigEndian.AppendUint32(display, 50)
	light := binary.BigEndian.AppendUint32(nil, 12000500)
	light = binary.BigEndian.AppendUint32(light, 4000000)
	src := func(extra ...[]byte) []byte {
		return pngFile(header(), chunk("cICP", []byte{9, 16, 0, 1}), bytes.Join(extra, nil), chunk("IDAT", compressed(t, []byte{0, 255, 1, 2})), chunk("IEND", nil))
	}
	raw := src(chunk("mDCV", display), chunk("cLLI", light))
	a := Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	h := m.HDR
	if h == nil || h.IsHDR == nil || !*h.IsHDR || h.SampleType != metadata.SampleInteger || h.MaxCLL == nil || *h.MaxCLL != 1200.05 || h.MaxFALL == nil || *h.MaxFALL != 400 {
		t.Fatal(h)
	}
	d := h.MasteringDisplay
	if d == nil || d.Chromaticities.Red.X != .68 || d.WhitePoint.Y != .329 || d.MaxLuminance != 1000 || d.MinLuminance != .005 || m.Color.Chromaticities.Red.X != .708 {
		t.Fatal(d)
	}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(raw), &out, metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Title"}}}); err != nil || !bytes.Contains(out.Bytes(), chunk("mDCV", display)) || !bytes.Contains(out.Bytes(), chunk("cLLI", light)) {
		t.Fatal(err)
	}
	unknown, err := a.Read(t.Context(), bytes.NewReader(src(chunk("cLLI", make([]byte, 8)))))
	if err != nil || unknown.HDR.MaxCLL != nil || unknown.HDR.MaxFALL != nil {
		t.Fatal(unknown, err)
	}
	for _, bad := range [][]byte{src(chunk("mDCV", display[:20])), src(chunk("cLLI", light[:7])), src(chunk("cLLI", light), chunk("cLLI", light))} {
		if _, err := a.Read(t.Context(), bytes.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid HDR chunks")
		}
	}
}
