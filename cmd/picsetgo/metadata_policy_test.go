package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestCLIConversionPolicies(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.iff")
	if _, msg, code := runCLI(t, "-set-title", "Sea", "-set-author", "Ada", "-set-copyright", "CC", "-set-metadata", "comments=private", "-set-metadata", "pixelAspectRatio=10:11", "-o", input, "../../testimgs/iff/ilbm_1plane_checker.iff"); code != 0 {
		t.Fatal(msg)
	}
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		policy string
		args   []string
		want   metadata.Fields
	}{
		{"preserve", nil, metadata.Fields{"title": {"Sea"}, "copyright": {"CC"}, "authors": {"Ada"}, "comments": {"private"}, "pixelAspectRatio": {"10:11"}}},
		{"descriptive", nil, metadata.Fields{"title": {"Sea"}, "copyright": {"CC"}, "authors": {"Ada"}, "comments": {"private"}}},
		{"technical", nil, metadata.Fields{"pixelAspectRatio": {"10:11"}}},
		{"none", nil, nil},
		{"copyright-only", nil, metadata.Fields{"copyright": {"CC"}}},
		{"privacy", nil, metadata.Fields{"title": {"Sea"}, "copyright": {"CC"}, "pixelAspectRatio": {"10:11"}}},
		{"custom", []string{"-metadata-fields", "comments,title"}, metadata.Fields{"title": {"Sea"}, "comments": {"private"}}},
		{"strict", []string{"-metadata-fields", "title,authors"}, metadata.Fields{"title": {"Sea"}, "authors": {"Ada"}}},
	} {
		t.Run(tc.policy, func(t *testing.T) {
			dst := filepath.Join(dir, tc.policy+".png")
			args := append([]string{"-metadata-policy", tc.policy}, tc.args...)
			if _, msg, code := runCLI(t, append(args, "-o", dst, input)...); code != 0 || msg != "" {
				t.Fatalf("exit %d: %s", code, msg)
			}
			m := cliMetadata(t, dst)
			if !reflect.DeepEqual(m.Fields, tc.want) {
				t.Fatalf("got %v want %v", m.Fields, tc.want)
			}
		})
	}
	if b, err := os.ReadFile(input); err != nil || !bytes.Equal(b, original) {
		t.Fatal("modified input")
	}
	// The native IFF encoder also exports text from Image.Meta by default.
	dst := filepath.Join(dir, "redacted.iff")
	if _, msg, code := runCLI(t, "-metadata-policy", "none", "-o", dst, input); code != 0 {
		t.Fatal(msg)
	}
	b, err := os.ReadFile(dst)
	if err != nil || bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("Ada")) || bytes.Contains(b, []byte("Sea")) {
		t.Fatal("metadata leaked through IFF encoder")
	}
}

func TestCLIConversionStrictAndWarnings(t *testing.T) {
	input, _ := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-title", "Island", "-set-author", "Björk", "-set-metadata", "description=Water", input); code != 0 {
		t.Fatal(msg)
	}
	dst := filepath.Join(t.TempDir(), "target.iff")
	if err := os.WriteFile(dst, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-metadata-policy", "strict"}, {"-metadata-policy", "descriptive", "-metadata-strict"}, {"-metadata-policy", "custom", "-metadata-fields", "authors", "-metadata-strict"}} {
		if _, msg, code := runCLI(t, append(args, "-o", dst, input)...); code != 1 || !strings.Contains(msg, "authors") {
			t.Fatalf("strict exit=%d, %s", code, msg)
		}
		if b, err := os.ReadFile(dst); err != nil || string(b) != "original" {
			t.Fatal("strict overwrote target")
		}
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", dst, input); code != 0 || !strings.Contains(msg, "skipped authors") || !strings.Contains(msg, "skipped description") {
		t.Fatalf("preserve exit=%d, %s", code, msg)
	}
	if got := cliMetadata(t, dst).Fields["title"]; len(got) != 1 || got[0] != "Island" {
		t.Fatal(got)
	}
}

func TestCLIRejectsInvalidConversionFlags(t *testing.T) {
	input, _ := metadataPNG(t)
	dst := filepath.Join(t.TempDir(), "out.png")
	for _, args := range [][]string{
		{"-metadata-policy", "bogus"}, {"-metadata-policy", "custom"}, {"-metadata-fields", "authors"},
		{"-metadata-policy", "preserve", "-info"}, {"-metadata-policy", "none", "-set-title", "bad"},
		{"-metadata-policy", "privacy", "-metadata-fields", "authors"}, {"-metadata-policy", "custom", "-metadata-fields", "title,typo"},
		{"-metadata-policy", "preserve", "-metadata-json"}, {"-metadata-policy", "custom", "-metadata-fields", "title,"},
	} {
		if _, msg, code := runCLI(t, append(args, "-o", dst, input)...); code != 2 {
			t.Errorf("%v exit %d: %s", args, code, msg)
		}
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("wrote output for invalid flags")
	}
}

func TestCLIPrivacyOmitsSourceSummary(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.iff")
	if _, msg, code := runCLI(t, "-set-author", "SecretName", "-o", input, "../../testimgs/iff/ilbm_1plane_checker.iff"); code != 0 {
		t.Fatal(msg)
	}
	stdout, stderr, code := runCLI(t, "-metadata-policy", "privacy", "-o", filepath.Join(dir, "out.png"), input)
	if code != 0 || strings.Contains(stdout+stderr, "SecretName") {
		t.Fatalf("privacy log leaked input: %q %q", stdout, stderr)
	}
}

func TestCLIConversionJPEGToWebP(t *testing.T) {
	input, _ := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-title", "Island", "-set-author", "Ada", "-set-metadata", "comments=Übertragung", input); code != 0 {
		t.Fatal(msg)
	}
	dir := t.TempDir()
	jpg := filepath.Join(dir, "result.jpg")
	webp := filepath.Join(dir, "result.webp")
	if _, msg, code := runCLI(t, "-metadata-policy", "strict", "-jpeg-quality", "80", "-o", jpg, input); code != 0 {
		t.Fatal(msg)
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", webp, jpg); code != 0 || strings.Contains(msg, "skipped comments") {
		t.Fatalf("WebP exit %d %v", code, msg)
	}
	m := cliMetadata(t, webp)
	if !reflect.DeepEqual(m.Fields, metadata.Fields{"title": {"Island"}, "authors": {"Ada"}, "comments": {"Übertragung"}}) {
		t.Fatalf("WebP fields: %v", m.Fields)
	}
}

func TestCLIConversionFallbackWithoutAdapter(t *testing.T) {
	src := filepath.Join(t.TempDir(), "sample.ff")
	if err := os.WriteFile(src, []byte("farbfeld\x00\x00\x00\x01\x00\x00\x00\x01\xff\xff\x00\x00\x00\x00\xff\xff"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "target.png")
	if _, msg, code := runCLI(t, "-metadata-policy", "strict", "-o", path, src); code != 1 {
		t.Fatalf("strict exit %d: %s", code, msg)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected output")
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", path, src); code != 0 || !strings.Contains(msg, "source metadata unavailable") {
		t.Fatalf("exit %d: %s", code, msg)
	}
}

func TestCLIPrivacyEditing(t *testing.T) {
	in, _ := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-author", "private", "-set-title", "Island", "-set-copyright", "notice", "-add-metadata", "comments=secret", in); code != 0 {
		t.Fatal(msg)
	}
	original, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "clean.png")
	for _, args := range [][]string{{"-keep-copyright"}, {"-remove-comments", "-set-title", "bad"}, {"-remove-gps", "-metadata"}, {"-strip-metadata", "-metadata-policy", "none"}, {"-remove-history", "-info"}} {
		if _, msg, code := runCLI(t, append(args, "-o", dst, in)...); code != 2 {
			t.Fatalf("%v %d %s", args, code, msg)
		}
	}
	if _, msg, code := runCLI(t, "-strip-metadata", "-keep-copyright", "-o", dst, in); code != 0 {
		t.Fatal(msg)
	}
	if got := cliMetadata(t, dst).Fields; !reflect.DeepEqual(got, metadata.Fields{"copyright": {"notice"}}) {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(in); err != nil || !bytes.Equal(b, original) {
		t.Fatal("changed source")
	}
	if _, msg, code := runCLI(t, "-remove-comments", "-remove-camera-serial", "-remove-lens-serial", "-remove-gps", "-remove-thumbnails", "-remove-history", in); code != 0 {
		t.Fatal(msg)
	}
	if got := cliMetadata(t, in).Fields; len(got["comments"]) != 0 || len(got["authors"]) != 1 {
		t.Fatal(got)
	}
	if _, msg, code := runCLI(t, "-remove-personal-data", in); code != 0 {
		t.Fatal(msg)
	}
	if got := cliMetadata(t, in).Fields; !reflect.DeepEqual(got, metadata.Fields{"title": {"Island"}}) {
		t.Fatal(got)
	}
}

func TestCLICapabilitiesAndPhoto(t *testing.T) {
	stdout, msg, code := runCLI(t, "-metadata-capabilities", "jpeg")
	if code != 0 || !strings.Contains(stdout, `"gpsLatitude"`) || !strings.Contains(stdout, `"supportedStandards"`) {
		t.Fatal(code, msg, stdout)
	}
	stdout, msg, code = runCLI(t, "-metadata-capabilities", "all")
	if code != 0 || !strings.Contains(stdout, `"ktx2"`) {
		t.Fatal(code, msg)
	}
	in, _ := metadataPNG(t)
	if _, msg, code = runCLI(t, "-set-metadata", "gpsLatitude=0", "-set-metadata", "cameraModel=OM", "-set-metadata", "iso=100", in); code != 0 {
		t.Fatal(msg)
	}
	stdout, msg, code = runCLI(t, "-metadata-json", in)
	if code != 0 || !strings.Contains(stdout, `"latitude": 0`) || !strings.Contains(stdout, `"model": "OM"`) {
		t.Fatal(code, msg, stdout)
	}
	for _, args := range [][]string{{"-metadata-capabilities=", "-metadata-json", in}, {"-metadata-capabilities", "all", "-metadata-capabilities", "jpeg"}, {"-metadata-capabilities", "wrong"}, {"-metadata-capabilities", "jpeg", "-strip-metadata", in}, {"-metadata-capabilities", "all", "-metadata-policy", "none", in}} {
		if _, _, code := runCLI(t, args...); code == 0 {
			t.Fatal(args)
		}
	}
}

func TestCLIConversionICC(t *testing.T) {
	input, _ := metadataPNG(t)
	dir := t.TempDir()
	profile, b := grayICCFile(t)
	if _, msg, code := runCLI(t, "-set-icc-profile", profile, input); code != 0 {
		t.Fatal(msg)
	}
	dst := filepath.Join(dir, "result.png")
	if _, msg, code := runCLI(t, "-metadata-policy", "strict", "-o", dst, input); code != 0 || msg != "" {
		t.Fatalf("PNG exit=%d: %s", code, msg)
	}
	if got := cliMetadata(t, dst); got.Color == nil || !bytes.Equal(got.Color.ICCProfile, b) {
		t.Error("missing Gray profile")
	}
	dst = filepath.Join(dir, "result.webp")
	if err := os.WriteFile(dst, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "strict", "-o", dst, input); code != 1 || !strings.Contains(msg, "iccProfile") {
		t.Errorf("strict exit=%d: %s", code, msg)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "original" {
		t.Error("strict replaced target")
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", dst, input); code != 0 || !strings.Contains(msg, "warning: skipped iccProfile") {
		t.Errorf("preserve exit=%d: %s", code, msg)
	}
	if got := cliMetadata(t, dst); got.Color != nil && len(got.Color.ICCProfile) > 0 {
		t.Error("assigned Gray profile to WebP")
	}
}

func TestCLIConversionPlaybackWarnings(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.gif")
	if _, msg, code := runCLI(t, "-set-metadata", "loopCount=3", "-o", input, "../../testimgs/gif/disposal-transparent.gif"); code != 0 {
		t.Fatal(msg)
	}
	for _, tc := range []struct {
		target, policy string
		want           []string
	}{
		{"out.png", "strict", []string{"animation", "4 frames", "still", "loop count", "3"}},
		{"out.anim", "preserve", []string{"frame duration", "frame[0]", "20 ms", "loop count", "3"}},
		{"out.gif", "preserve", nil},
	} {
		t.Run(tc.target, func(t *testing.T) {
			dst := filepath.Join(dir, tc.target)
			_, msg, code := runCLI(t, "-metadata-policy", tc.policy, "-o", dst, input)
			if code != 0 || strings.Contains(msg, "skipped") || tc.want == nil && msg != "" {
				t.Fatalf("exit %d: %s", code, msg)
			}
			for _, w := range tc.want {
				if !strings.Contains(msg, w) {
					t.Errorf("missing %q in %q", w, msg)
				}
			}
			if _, err := os.Stat(dst); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCLIConversionFrameDiagnostics(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "input.anim")
	if _, msg, code := runCLI(t, "-set-title", "Global", "-set-metadata", "frame[1].title=Two", "-o", src, "../../testimgs/iff/anim5_opaque.iff"); code != 0 {
		t.Fatal(msg)
	}
	dst := filepath.Join(dir, "result.gif")
	_, msg, code := runCLI(t, "-metadata-policy", "preserve", "-o", dst, src)
	if code != 0 || !strings.Contains(msg, "skipped title:") || !strings.Contains(msg, "skipped frame[1].title:") {
		t.Errorf("exit %d: %s", code, msg)
	}
	_, msg, code = runCLI(t, "-metadata-policy", "strict", "-o", dst, src)
	if code != 1 || !strings.Contains(msg, "frame[1].title:") {
		t.Errorf("exit %d: %s", code, msg)
	}
}

func TestCLIPrivacyKeepsMatchingDensity(t *testing.T) {
	input, _ := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-metadata", "dpi=300:150", "-set-metadata", "cameraSerial=private", input); code != 0 {
		t.Fatal(msg)
	}
	for _, name := range []string{"output.jpg", "output.png"} {
		dst := filepath.Join(t.TempDir(), name)
		if _, msg, code := runCLI(t, "-metadata-policy", "privacy", "-metadata-strict", "-o", dst, input); code != 0 || msg != "" {
			t.Fatalf("exit %d: %s", code, msg)
		}
		m := cliMetadata(t, dst)
		if dpi := m.Technical.DPI; dpi == nil || dpi.X != 300 || dpi.Y != 150 || m.Fields[metadata.CameraSerial] != nil {
			t.Errorf("%s: dpi=%v fields=%v", name, dpi, m.Fields)
		}
	}
}

func TestCLIPHMCommentTransfer(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "input.phm"), filepath.Join(dir, "output.png")
	if err := os.WriteFile(input, []byte("Ph\n# Küste\n# Licht\n1 1\n1\n\x3c\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, msg, code := runCLI(t, "-metadata-policy", "strict", "-o", output, input); code != 0 {
		t.Fatalf("exit %d: %s", code, msg)
	}
	if got := cliMetadata(t, output).Fields[metadata.Comments]; !reflect.DeepEqual(got, []string{"Küste", "Licht"}) {
		t.Fatalf("comments: %q", got)
	}
}
