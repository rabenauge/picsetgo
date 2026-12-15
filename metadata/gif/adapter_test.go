package gif_test

import (
	"bytes"
	"errors"
	stdgif "image/gif"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/gif"
)

func registry(t *testing.T) *metadata.Registry {
	t.Helper()
	var r metadata.Registry
	if err := r.Register(gif.Adapter{}); err != nil {
		t.Fatal(err)
	}
	return &r
}

func update(t *testing.T, r *metadata.Registry, src []byte, patch metadata.Patch) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := r.Update(t.Context(), "gif", bytes.NewReader(src), &out, patch); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestRegistryAnimationComments(t *testing.T) {
	r := registry(t)
	caps, err := r.Capabilities("gif")
	commentCaps := metadata.FieldCapabilities{Read: true, Set: true, Add: true, Remove: true, Multiple: true}
	if err != nil || !caps.Fields[metadata.PixelAspectRatio].Set || caps.Fields[metadata.Comments] != commentCaps || !caps.SupportsFrameMetadata {
		t.Fatal(caps, err)
	}

	// These are complete extensions, including their original sub-block boundaries.
	const (
		first    = "!\xfe\x01o\x02ne\x00"
		second   = "!\xfe\x02tw\x01o\x00"
		empty    = "!\xfe\x00"
		opaque   = "!\xfe\x01\xff\x02;!\x00"
		app      = "!\xff\x0bEXAMPLE!1.0\x04!\xfe,;\x00"
		plain    = "!\x01\x0c\x00\x00\x00\x00\x04\x00\x03\x00\x01\x01\x01\x00\x03abc\x00"
		trailing = "\xff!\xfe\x03end\x00"
	)
	for _, tc := range []struct {
		name          string
		secondControl int
	}{
		{"disposal-opaque.gif", 73},
		{"disposal-transparent.gif", 55},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, err := os.ReadFile(filepath.Join("..", "..", "testimgs", "gif", tc.name))
			if err != nil {
				t.Fatal(err)
			}
			// Pillow fixtures have a 4-color global table and local frame palettes.
			// Put comments before the first frame and between the first two frames.
			if base[tc.secondControl] != '!' || base[tc.secondControl+1] != 0xf9 || base[len(base)-1] != ';' {
				t.Fatal("fixture block positions changed")
			}
			withComments := func(before, between, after string) []byte {
				return bytes.Join([][]byte{
					base[:25], []byte(before + app), base[25:tc.secondControl],
					[]byte(opaque + between + plain), base[tc.secondControl : len(base)-1],
					[]byte(after + ";" + trailing),
				}, nil)
			}
			src := withComments(first, second, empty)
			m, err := r.Read(t.Context(), "gif", bytes.NewReader(src))
			if err != nil {
				t.Fatal(err)
			}
			if m.Format != "gif" || m.Variant != "GIF89a" || m.Width != 4 || m.Height != 3 || len(m.FrameFields) != 0 {
				t.Fatalf("unexpected GIF metadata: %+v", m)
			}
			if s := m.SourcesFor(metadata.Comments); len(s) != 1 || s[0].Name != "Comment" || !slices.Equal(s[0].Values, m.Fields[metadata.Comments]) || len(m.Conflicts) != 0 {
				t.Fatal(s)
			}
			if !slices.Equal(m.Fields[metadata.Comments], []string{"one", "two", ""}) || len(m.Warnings) == 0 {
				t.Fatalf("comments %q, warnings %v", m.Fields[metadata.Comments], m.Warnings)
			}
			payloads := []string{"one", "\xff;!", "two", ""}
			if len(m.Native) != len(payloads) {
				t.Fatalf("native comments: %+v", m.Native)
			}
			for i, block := range m.Native {
				if block.Standard != "GIF" || block.Name != "Comment" || block.Frame != nil || string(block.Data) != payloads[i] {
					t.Fatalf("native comment %d: %+v", i, block)
				}
			}

			before, err := stdgif.DecodeAll(bytes.NewReader(base))
			if err != nil {
				t.Fatal(err)
			}
			for _, edit := range []struct {
				name  string
				patch metadata.Patch
				want  []byte
			}{
				{"no patch", nil, src},
				{"set same", metadata.Patch{{Op: metadata.Set, Field: metadata.Comments, Values: []string{"one", "two", ""}}}, src},
				{"add", metadata.Patch{{Op: metadata.Add, Field: metadata.Comments, Values: []string{"", "Z"}}},
					withComments(first, second, empty+empty+"!\xfe\x01Z\x00")},
				{"replace and append", metadata.Patch{
					{Op: metadata.Set, Field: metadata.Comments, Values: []string{"1", "2", "3"}},
					{Op: metadata.Add, Field: metadata.Comments, Values: []string{"4"}},
				}, withComments("!\xfe\x011\x00", "!\xfe\x012\x00", "!\xfe\x013\x00!\xfe\x014\x00")},
				{"shorten", metadata.Patch{{Op: metadata.Set, Field: metadata.Comments, Values: []string{"x"}}},
					withComments("!\xfe\x01x\x00", "", "")},
				// Remove applies only to normalized text. The opaque comment stays
				// between frames, with its original payload and sub-block splits.
				{"remove", metadata.Patch{{Op: metadata.Remove, Field: metadata.Comments}}, withComments("", "", "")},
			} {
				t.Run(edit.name, func(t *testing.T) {
					got := update(t, r, src, edit.patch)
					if !bytes.Equal(got, edit.want) {
						t.Fatalf("unexpected rewrite\n got %x\nwant %x", got, edit.want)
					}
					after, err := stdgif.DecodeAll(bytes.NewReader(got))
					if err != nil {
						t.Fatal(err)
					}
					// Includes decoded pixel indices, bounds, transparency,
					// palettes, background index, loop count, delay and disposal.
					if !reflect.DeepEqual(before, after) {
						t.Fatal("decoded animation changed")
					}
				})
			}
		})
	}
}

// A GIF87a still with a 1x1 logical screen and a two-entry global palette.
const still = "GIF87a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff" +
	",\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"

func TestFirstCommentUpgradesGIF87a(t *testing.T) {
	r := registry(t)
	text := strings.Repeat("x", 510) + "\r\n\t~"
	src := []byte(still)
	patch := metadata.Patch{{Op: metadata.Add, Field: metadata.Comments, Values: []string{text}}}
	remove := metadata.Change{Op: metadata.Remove, Field: metadata.Comments}
	if got := update(t, r, src, append(slices.Clone(patch), remove)); !bytes.Equal(got, src) {
		t.Fatal("canceled insertion changed GIF87a")
	}
	m, err := r.Read(t.Context(), "gif", bytes.NewReader(src))
	if err != nil || m.Variant != "GIF87a" || len(m.Fields) != 0 {
		t.Fatal(m, err)
	}
	got := update(t, r, src, patch)
	if !bytes.HasPrefix(got, []byte("GIF89a"+still[6:19]+"!\xfe")) || !bytes.HasSuffix(got, []byte(still[19:])) {
		t.Fatal("first comment changed the image or did not promote to GIF89a")
	}
	m, err = r.Read(t.Context(), "gif", bytes.NewReader(got))
	if err != nil || m.Variant != "GIF89a" || !slices.Equal(m.Fields[metadata.Comments], []string{text}) || len(m.Warnings) != 0 {
		t.Fatal(m, err)
	}
	if _, err := stdgif.DecodeAll(bytes.NewReader(got)); err != nil {
		t.Fatal(err)
	}
}

func TestAppendBesideExistingComment(t *testing.T) {
	const old = "!\xfe\x03old\x00"
	const extra = "!\xfe\x03new\x00"
	const gce = "!\xf9\x04\x00\x05\x00\x00\x00"
	before := "GIF89a" + still[6:19] + gce + old
	src := []byte(before + still[19:])
	out := update(t, registry(t), src, metadata.Patch{{Field: metadata.Comments, Op: metadata.Add, Values: []string{"new"}}})
	if !bytes.Equal(out, []byte(before+extra+still[19:])) {
		t.Fatal("added comment lost its position relative to the image")
	}
	g, err := stdgif.DecodeAll(bytes.NewReader(out))
	if err != nil || !slices.Equal(g.Delay, []int{5}) {
		t.Fatal("comment interrupted graphic control scope", err)
	}
}

func FuzzCommentRewrite(f *testing.F) {
	f.Add([]byte(still))
	f.Add([]byte("GIF89a" + still[6:19] + "!\xfe\x01a\x01b\x00!\xfe\x01\xff\x00" + still[19:] + "tail"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		a := gif.Adapter{}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &dst, nil); err != nil {
			if dst.Len() != 0 {
				t.Fatal("invalid input produced output")
			}
			return
		}
		if !bytes.Equal(data, dst.Bytes()) {
			t.Fatal("no-op changed GIF bytes")
		}
		dst.Reset()
		p := metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"GIF test", ""}}}
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &dst, p); err != nil {
			if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
				t.Fatalf("unexpected rewrite failure: %v", err)
			}
			return
		}
		identical := bytes.Equal(dst.Bytes(), data)
		m, err := a.Read(t.Context(), &dst)
		if err != nil || (!identical && m.Variant != "GIF89a") || !slices.Equal(m.Fields[metadata.Comments], p[0].Values) {
			t.Fatal("comment round trip", err, m)
		}
	})
}

func TestRejectedEditsWriteNothing(t *testing.T) {
	r := registry(t)
	idx := 0
	for _, tc := range []struct {
		name   string
		change metadata.Change
		err    error
	}{
		{"unicode", metadata.Change{Op: metadata.Add, Field: metadata.Comments, Values: []string{"Köln"}}, metadata.ErrInvalidPatch},
		{"NUL", metadata.Change{Op: metadata.Add, Field: metadata.Comments, Values: []string{"a\x00b"}}, metadata.ErrInvalidPatch},
		{"DEL", metadata.Change{Op: metadata.Add, Field: metadata.Comments, Values: []string{"\x7f"}}, metadata.ErrInvalidPatch},
		{"form feed", metadata.Change{Op: metadata.Set, Field: metadata.Comments, Values: []string{"\f"}}, metadata.ErrInvalidPatch},
		{"frame", metadata.Change{Op: metadata.Remove, Field: metadata.Comments, Frame: &idx}, metadata.ErrUnsupported},
		{"title", metadata.Change{Op: metadata.Set, Field: metadata.Title, Values: []string{"title"}}, metadata.ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := metadata.Patch{{Op: metadata.Add, Field: metadata.Comments, Values: []string{"first"}}, tc.change}
			if err := r.Validate("gif", patch); !errors.Is(err, tc.err) {
				t.Fatalf("Validate: got %v, want %v", err, tc.err)
			}
			var dst bytes.Buffer
			err := (gif.Adapter{}).Rewrite(t.Context(), strings.NewReader(still), &dst, patch)
			if !errors.Is(err, tc.err) || dst.Len() != 0 {
				t.Fatalf("Rewrite: got %v, %d output bytes", err, dst.Len())
			}
		})
	}
}

func TestPrivacyAnimation(t *testing.T) {
	base, err := os.ReadFile("../../testimgs/gif/disposal-opaque.gif")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Join([][]byte{base[:25], []byte("!\xfe\x03Ada\x00!\xff\x0bEXAMPLE!1.0\x03Ada\x00"), base[25:], []byte("Ada")}, nil)
	var dst bytes.Buffer
	if err := registry(t).Sanitize(t.Context(), "gif", bytes.NewReader(data), &dst, metadata.StripMetadata); err != nil || !bytes.Equal(dst.Bytes(), base) {
		t.Fatal(err)
	}
}

func TestGIFPixelAspectRatio(t *testing.T) {
	r := registry(t)
	src, err := os.ReadFile("../../testimgs/gif/disposal-opaque.gif")
	if err != nil {
		t.Fatal(err)
	}
	out := update(t, r, src, metadata.Patch{{Op: metadata.Set, Field: "pixelAspectRatio", Values: []string{"3:2"}}})
	if out[12] != 81 || !bytes.Equal(out[13:], src[13:]) {
		t.Fatal("changed frame data or wrong aspect")
	}
	m, err := r.Read(t.Context(), "gif", bytes.NewReader(out))
	if err != nil || !slices.Equal(m.Fields["pixelAspectRatio"], []string{"3:2"}) {
		t.Fatal(m, err)
	}
	if !bytes.Equal(src, update(t, r, out, metadata.Patch{{Op: metadata.Remove, Field: "pixelAspectRatio"}})) {
		t.Fatal("removal")
	}
	if err = r.Validate("gif", metadata.Patch{{Op: metadata.Set, Field: "pixelAspectRatio", Values: []string{"4:3"}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Fatal("unrepresentable ratio", err)
	}
}

func TestSingleTransparentGIFAndPlainTextScope(t *testing.T) {
	const header = "GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff"
	const image = ",\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02\x44\x01\x00"
	const ctrl = "!\xf9\x04\x01\x00\x00\x00\x00"
	const text = "!\x01\x0c\x00\x00\x00\x00\x01\x00\x01\x00\x01\x01\x00\x01\x01X\x00"
	r := registry(t)
	m, err := r.Read(t.Context(), "gif", strings.NewReader(header+ctrl+image+";"))
	if err != nil || m.Animation != nil {
		t.Error("static GIF reported as animated", err)
	}
	src := []byte(header + ctrl + text + image + image + ";")
	data := update(t, r, src, metadata.Patch{{Field: "frameDuration", Frame: new(0), Op: metadata.Set, Values: []string{"50"}}})
	if !bytes.Contains(data, []byte(ctrl+text+"!\xf9\x04\x00\x05\x00\x00\x00"+image)) {
		t.Error("plain text control was overwritten")
	}
}
