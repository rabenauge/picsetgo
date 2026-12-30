package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func metadataPNG(t *testing.T) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "misnamed.jpg")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path, b.Bytes()
}

func cliMetadata(t *testing.T, path string) metadata.Metadata {
	t.Helper()
	out, stderr, code := runCLI(t, "-metadata-json", path)
	var m metadata.Metadata
	if code != 0 || stderr != "" || json.Unmarshal([]byte(out), &m) != nil {
		t.Fatalf("metadata-json exit=%d, %s %s", code, stderr, out)
	}
	return m
}

func TestMetadataCLIEditAndInspect(t *testing.T) {
	path, orig := metadataPNG(t)
	dst := filepath.Join(t.TempDir(), "result.png")
	_, stderr, code := runCLI(t, "-set-title", "Küste", "-set-author", "Bodo Hinüber", "-add-metadata", "authors=Ada", "-set-copyright", "2026", "-set-metadata", "description=a=b", "-o", dst, path)
	if code != 0 {
		t.Fatalf("edit exit=%d %s", code, stderr)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, orig) {
		t.Fatal("input overwritten")
	}
	m := cliMetadata(t, dst)
	if m.Format != "png" || m.Width != 3 || m.Height != 2 || !slices.Equal(m.Fields[metadata.Authors], []string{"Bodo Hinüber", "Ada"}) || !slices.Equal(m.Fields[metadata.Description], []string{"a=b"}) || len(m.Native) == 0 {
		t.Fatalf("metadata %+v", m)
	}
	out, stderr, code := runCLI(t, "-metadata", dst)
	if sources := m.SourcesFor(metadata.Authors); len(sources) != 1 || sources[0].Standard != "PNG" || sources[0].Name != "Author" ||
		!sources[0].Selected || !slices.Equal(sources[0].Values, m.Fields[metadata.Authors]) || len(m.Conflicts) != 0 {
		t.Fatal(m.FieldSources)
	}
	if code != 0 || !strings.Contains(out, "fieldSources=") || !strings.Contains(out, "Küste") || !strings.Contains(out, "2026") {
		t.Fatalf("read exit=%d %s %s", code, out, stderr)
	}
	_, stderr, code = runCLI(t, "-set-title=", "-remove-metadata", "authors", dst)
	if code != 0 {
		t.Fatalf("update exit=%d %s", code, stderr)
	}
	m = cliMetadata(t, dst)
	if !slices.Equal(m.Fields[metadata.Title], []string{""}) || m.Fields[metadata.Authors] != nil {
		t.Fatalf("fields %+v", m.Fields)
	}
	b, err := os.ReadFile(dst)
	if err != nil || !bytes.Contains(b, orig[33:len(orig)-12]) {
		t.Fatal("compressed IDAT changed")
	}
}

func TestMetadataCLIFailure(t *testing.T) {
	path, orig := metadataPNG(t)
	for _, args := range [][]string{
		{"-metadata", "-info"}, {"-metadata", "-metadata-json"}, {"-metadata", "-set-author", "Ada"},
		{"-set-title", "Ada", "-format", "png"}, {"-metadata", "-o", path}, {"-metadata-format", "png"},
		{"-set-metadata", "title"}, {"-set-title", "Ada", "-o", ""},
	} {
		if _, _, code := runCLI(t, append(args, path)...); code != 2 {
			t.Errorf("%q: exit=%d", args, code)
		}
	}
	for _, args := range [][]string{{"-set-title", "Ada", "-remove-metadata", "gps"}, {"-metadata-format", "iff", "-set-title", "test"}} {
		if _, _, code := runCLI(t, append(args, path)...); code != 1 {
			t.Errorf("%q: exit=%d", args, code)
		}
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, orig) {
		t.Fatal("input modified")
	}
	if _, err := os.Stat(strings.TrimSuffix(path, ".jpg") + ".png"); !os.IsNotExist(err) {
		t.Fatal("unexpected conversion")
	}
}

func TestMetadataCLIRejectsBrokenInput(t *testing.T) {
	dst, orig := metadataPNG(t)
	path := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(path, orig[:len(orig)-4], 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCLI(t, "-set-title", "new", "-o", dst, path); code != 1 {
		t.Fatalf("exit=%d", code)
	}
	if b, err := os.ReadFile(dst); err != nil || !bytes.Equal(b, orig) {
		t.Fatal("existing destination lost")
	}
}

func TestMetadataCLICopy(t *testing.T) {
	src, _ := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-title", "Island", "-set-author", "Björk", src); code != 0 {
		t.Fatal(msg)
	}
	original, err := os.ReadFile("../../testimgs/iff/24.iff")
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "photo.iff")
	if err := os.WriteFile(dst, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCLI(t, "-copy-metadata", src, "-metadata-strict", dst); code != 1 {
		t.Fatalf("strict: %d", code)
	}
	if b, err := os.ReadFile(dst); err != nil || !bytes.Equal(b, original) {
		t.Fatal("strict copy changed target")
	}
	_, msg, code := runCLI(t, "-copy-metadata", src, dst)
	if code != 0 || !strings.Contains(msg, "authors") {
		t.Fatalf("copy exit=%d, %s", code, msg)
	}
	m := cliMetadata(t, dst)
	if !slices.Equal(m.Fields[metadata.Title], []string{"Island"}) || m.Fields[metadata.Authors] != nil {
		t.Fatalf("copied %v", m.Fields)
	}
	if b, err := os.ReadFile(dst); err != nil || !bytes.HasSuffix(b, original[40:]) {
		t.Fatal("copy changed target BODY")
	}
	if _, _, code := runCLI(t, "-copy-metadata", src, "-o", src, dst); code == 0 {
		t.Fatal("overwriting metadata source allowed")
	}
}

func TestCopySelectedPhotoMetadata(t *testing.T) {
	src, _ := metadataPNG(t)
	dst, original := metadataPNG(t)
	if _, msg, code := runCLI(t, "-set-title", "Sea", "-set-metadata", "cameraModel=OM", "-set-metadata", "cameraSerial=private", "-set-metadata", "gpsLatitude=0", "-set-metadata", "licenseURL=https://example.org", src); code != 0 {
		t.Fatal(msg)
	}
	if _, msg, code := runCLI(t, "-copy-metadata", src, dst); code != 0 {
		t.Fatal(msg)
	}
	if m := cliMetadata(t, dst); m.Camera != nil || m.GPS != nil || len(m.Fields) != 1 {
		t.Fatal(m.Fields)
	}
	if _, msg, code := runCLI(t, "-copy-metadata", src, "-metadata-fields", "cameraModel,gpsLatitude,licenseURL", "-metadata-strict", "-set-metadata", "cameraModel=override", dst); code != 0 {
		t.Fatal(msg)
	}
	m := cliMetadata(t, dst)
	if m.Camera == nil || m.Camera.Model != "override" || m.Camera.SerialNumber != "" || m.GPS == nil || *m.GPS.Latitude != 0 || m.Rights == nil || m.Rights.LicenseURL != "https://example.org" {
		t.Fatal(m.Fields)
	}
	if _, msg, code := runCLI(t, "-copy-metadata", src, "-metadata-fields", "all", dst); code != 0 {
		t.Fatal(msg)
	}
	if m = cliMetadata(t, dst); m.Camera == nil || m.Camera.SerialNumber != "private" {
		t.Fatal(m.Fields)
	}
	before, err := os.ReadFile(dst)
	if err != nil || !bytes.Contains(before, original[33:len(original)-12]) {
		t.Fatal("IDAT changed", err)
	}
	for _, value := range []string{"", "typo", "all,title", "iso,"} {
		if _, _, code := runCLI(t, "-copy-metadata", src, "-metadata-fields", value, dst); code == 0 {
			t.Fatal(value)
		}
	}
	if after, _ := os.ReadFile(dst); !bytes.Equal(before, after) {
		t.Fatal("invalid selection changed target")
	}
}

func TestMetadataCLICustomAndPhysical(t *testing.T) {
	path, orig := metadataPNG(t)
	_, stderr, code := runCLI(t, "-set-metadata", "custom=Studio=Nord", "-set-metadata", "dpi=254", "-set-metadata", "gamma=0.45455", path)
	if code != 0 {
		t.Fatal(stderr)
	}
	out, stderr, code := runCLI(t, "-metadata-json", path)
	if code != 0 {
		t.Fatal(stderr)
	}
	var doc struct {
		Descriptive struct{ Custom map[string][]string }
		Technical   struct {
			DPI   struct{ X, Y float64 }
			Gamma float64
		}
	}
	if json.Unmarshal([]byte(out), &doc) != nil || !slices.Equal(doc.Descriptive.Custom["Studio"], []string{"Nord"}) || doc.Technical.DPI.X != 254 || doc.Technical.DPI.Y != 254 || doc.Technical.Gamma != 0.45455 {
		t.Fatal(out)
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Contains(b, orig[33:len(orig)-12]) {
		t.Fatal("pixel data changed", err)
	}
}

func TestMetadataCLICameraAndLocation(t *testing.T) {
	path, _ := metadataPNG(t)
	dst := filepath.Join(t.TempDir(), "photo.png")
	_, stderr, code := runCLI(t, "-set-metadata", "flash=0", "-set-metadata", "exposureCompensation=0", "-set-metadata", "focusDistance=infinity", "-set-metadata", "city=Köln", "-o", dst, path)
	if code != 0 {
		t.Fatal(stderr)
	}
	m := cliMetadata(t, dst)
	c := m.Camera
	if c == nil || c.FlashMode == nil || *c.FlashMode != 0 || c.FlashFired == nil || *c.FlashFired || c.ExposureCompensation == nil || *c.ExposureCompensation != 0 || !c.FocusAtInfinity || c.FocusDistance != nil || m.Location == nil || m.Location.City != "Köln" {
		t.Fatal(c, m.Location)
	}
	out, stderr, code := runCLI(t, "-metadata", dst)
	if code != 0 || !strings.Contains(out, "location") || !strings.Contains(out, "Köln") {
		t.Fatal(out, stderr)
	}
}

func TestMetadataCLIFrameTiming(t *testing.T) {
	src := "../../testimgs/gif/disposal-opaque.gif"
	dst := filepath.Join(t.TempDir(), "edit.gif")
	_, stderr, code := runCLI(t, "-set-metadata", "frame[1].frameDuration=370", "-set-metadata", "loopCount=0", "-o", dst, src)
	if code != 0 {
		t.Fatal(stderr)
	}
	m := cliMetadata(t, dst)
	if m.Animation == nil || m.Animation.FrameDurations[1] != 370 || m.Animation.LoopMode != "infinite" {
		t.Fatal(m.Animation)
	}
	out, _, code := runCLI(t, "-metadata", dst)
	if code != 0 || !strings.Contains(out, "animation=") {
		t.Fatal(out)
	}
}

func TestCLITextureWithoutRaster(t *testing.T) {
	path := filepath.Join(t.TempDir(), "misnamed.png")
	data := []byte{0x13, 0xab, 0xa1, 0x5c, 6, 6, 1, 16, 0, 0, 8, 0, 0, 1, 0, 0}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	m := cliMetadata(t, path)
	if m.Format != "astc" || m.Texture == nil || m.Texture.BitsPerPixelExact != 128.0/36 || m.Texture.BitsPerPixel != 0 {
		t.Fatal(m)
	}
	if _, _, code := runCLI(t, "-set-title", "test", path); code == 0 {
		t.Fatal("read-only texture accepted a patch")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(data, after) {
		t.Fatal("input changed", err)
	}
}

func TestMetadataCLIMergeClear(t *testing.T) {
	src, _ := metadataPNG(t)
	dst, _ := metadataPNG(t)
	for _, args := range [][]string{{"-set-title", "source", "-set-author", "Ada", "-set-metadata", "gpsLatitude=10", src}, {"-set-title", "target", "-set-copyright", "holder", "-set-author", "Max", dst}} {
		if _, msg, code := runCLI(t, args...); code != 0 {
			t.Fatal(msg)
		}
	}
	before, _ := os.ReadFile(dst)
	for _, args := range [][]string{
		{"-merge-metadata", src, "-merge-mode", "error"},
		{"-merge-metadata", src, "-o", src},
		{"-clear-metadata", "descriptive", "-set-title", "mixed"},
		{"-clear-metadata", "technical"},
		{"-clear-metadata", "wrong"},
		{"-clear-metadata", "gps", "-strip-metadata"},
		{"-merge-mode", "replace"},
		{"-merge-metadata", src, "-metadata-policy", "none"},
	} {
		if _, _, code := runCLI(t, append(args, dst)...); code == 0 {
			t.Fatal(args)
		}
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, before) {
		t.Fatal("failed edit changed target")
	}
	out := filepath.Join(t.TempDir(), "out.png")
	if _, msg, code := runCLI(t, "-merge-metadata", src, "-merge-mode", "union", "-metadata-fields", "authors,title", "-o", out, dst); code != 0 || !strings.Contains(msg, "title") {
		t.Fatal(code, msg)
	}
	m := cliMetadata(t, out)
	if !slices.Equal(m.Fields["authors"], []string{"Max", "Ada"}) || !slices.Equal(m.Fields["title"], []string{"target", "source"}) || m.GPS != nil {
		t.Fatal(m)
	}
	if _, msg, code := runCLI(t, "-merge-metadata", src, "-metadata-groups", "gps", out); code != 0 {
		t.Fatal(msg)
	}
	if cliMetadata(t, out).GPS == nil {
		t.Fatal("missing GPS")
	}
	if _, msg, code := runCLI(t, "-clear-metadata", "descriptive,gps", out); code != 0 {
		t.Fatal(msg)
	}
	m = cliMetadata(t, out)
	if m.GPS != nil || m.Fields["title"] != nil || m.Fields["authors"] != nil || m.Fields["copyright"][0] != "holder" {
		t.Fatal(m)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, before) {
		t.Fatal("changed original")
	}
}

func grayICCFile(t *testing.T) (string, []byte) {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "gray.icc")
	b := make([]byte, 132)
	binary.BigEndian.PutUint32(b, 132)
	b[8] = 4
	copy(b[12:], "mntrGRAYXYZ ")
	copy(b[36:], "acsp")
	if err := os.WriteFile(profile, b, 0600); err != nil {
		t.Fatal(err)
	}
	return profile, b
}

func TestCLIBinaryProfile(t *testing.T) {
	src, original := metadataPNG(t)
	profile, b := grayICCFile(t)
	extracted := filepath.Join(t.TempDir(), "out.icc")
	for _, args := range [][]string{{"-set-icc-profile", profile, src}, {"-extract-icc-profile", "-o", extracted, src}} {
		if _, msg, code := runCLI(t, args...); code != 0 {
			t.Fatal(msg)
		}
	}
	if got, err := os.ReadFile(extracted); err != nil || !bytes.Equal(got, b) {
		t.Fatal(err)
	}
	if out, _, code := runCLI(t, "-metadata", src); code != 0 || !strings.Contains(out, "iccColorSpace") || strings.Contains(out, "iccProfile\"") {
		t.Fatal(out)
	}
	for _, args := range [][]string{{"-extract-icc-profile", "-o", src, src}, {"-remove-icc-profile", "-set-title", "x", src}, {"-set-icc-profile", src, src}} {
		if _, _, code := runCLI(t, args...); code == 0 {
			t.Fatal(args)
		}
	}
	if _, msg, code := runCLI(t, "-remove-icc-profile", src); code != 0 {
		t.Fatal(msg)
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, original) {
		t.Fatal("image changed")
	}
}

func TestCLIColorAndHDR(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.hdr")
	if err := os.WriteFile(path, []byte("#?RADIANCE\nEXPOSURE=2\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := cliMetadata(t, path)
	if m.HDR == nil || m.HDR.Exposure == nil || *m.HDR.Exposure != 2 || m.Color == nil || m.Color.TransferFunction != "Linear" {
		t.Fatal(m)
	}
	out, msg, code := runCLI(t, "-metadata", path)
	if code != 0 || !strings.Contains(out, "hdr=") || !strings.Contains(out, "color=") {
		t.Fatal(out, msg)
	}
}

func TestRetroMetadataCLI(t *testing.T) {
	path := "../../testimgs/iff/ilbm_ham8_aga_gradient.iff"
	out, stderr, code := runCLI(t, "-metadata", path)
	if code != 0 || stderr != "" {
		t.Fatal(code, stderr)
	}
	for _, want := range []string{"retro=", `"platform":"Amiga"`, `"chipset":"AGA"`, `"bitplanes":8`, `"paletteSize":64`, `"BODY":1`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if strings.Contains(out, "colorRegisters") || strings.Contains(out, "nativeComponents") || strings.Contains(out, `"palette":[`) {
		t.Fatal("text summary includes full data tables")
	}
	m := cliMetadata(t, path)
	if m.Retro == nil || len(m.Retro.ColorRegisters) != 64 || len(m.Retro.NativeComponents) != 4 {
		t.Fatal("incomplete JSON output")
	}
	png, _ := metadataPNG(t)
	if out, _, code := runCLI(t, "-metadata", png); code != 0 || strings.Contains(out, "retro=") {
		t.Fatal(out)
	}
}

func TestRetroCycleSummary(t *testing.T) {
	m := &metadata.Metadata{Format: "iff", Retro: &metadata.RetroMetadata{
		ColorCycling: []metadata.ColorCycle{
			{Source: "CRNG", Low: 0, High: 2, Active: true, Ticks: 1, TimeBase: 60},
			{Source: "CCRT", Low: 1, High: 3, Reverse: true},
		},
	}}
	var out bytes.Buffer
	if err := printMetadata(&out, m); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"retro.cycle[0]=CRNG 0..2 forward active 1/60 s per step", "retro.cycle[1]=CCRT 1..3 reverse inactive"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in %s", want, out.String())
		}
	}
}

func TestMetadataSidecars(t *testing.T) {
	path, original := metadataPNG(t)
	dir := t.TempDir()
	backup := filepath.Join(dir, "title.json")
	dst := filepath.Join(dir, "out.png")
	for _, args := range [][]string{
		{"-set-title", "Küste", path},
		{"-export-metadata-json", "-o", backup, path},
		{"-set-title", "other", "-set-author", "Ada", path},
		{"-import-metadata-json", backup, "-o", dst, path},
	} {
		if _, stderr, code := runCLI(t, args...); code != 0 {
			t.Fatalf("%v: %s", args, stderr)
		}
	}
	m := cliMetadata(t, dst)
	if !slices.Equal(m.Fields[metadata.Title], []string{"Küste"}) || !slices.Equal(m.Fields[metadata.Authors], []string{"Ada"}) {
		t.Fatal(m.Fields)
	}
	edited, err := os.ReadFile(dst)
	i := bytes.Index(original, []byte("IDAT"))
	if err != nil || i < 0 || !bytes.Contains(edited, original[i:i+4+int(binary.BigEndian.Uint32(original[i-4:i]))]) {
		t.Fatal("image data changed", err)
	}
	report, _, _ := runCLI(t, "-metadata-json", dst)
	if patch, err := metadata.ImportJSON([]byte(report)); err != nil || len(patch) != 2 {
		t.Fatal(err, patch)
	}
	for _, args := range [][]string{
		{"-export-metadata-json", "-o", backup, path},
		{"-import-metadata-json", backup, "-o", backup, path},
		{"-import-metadata-json", backup, "-set-title", "conflict", path},
		{"-recursive", "-metadata", path},
		{"-metadata-batch", "-set-title", "x", dir},
		{"-metadata-batch", "-set-title", "x", "-o", filepath.Join(dir, "inside"), dir},
	} {
		if _, _, code := runCLI(t, args...); code == 0 {
			t.Fatal(args)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "inside")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestMetadataBatch(t *testing.T) {
	path, original := metadataPNG(t)
	dir := filepath.Dir(path)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.jpg"), original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink(path, filepath.Join(dir, "link.jpg"))
	out, stderr, code := runCLI(t, "-metadata-batch", "-metadata-json", dir)
	if code == 0 || !strings.Contains(stderr, "2 files processed, 1 failed") || strings.Count(out, "\n") != 2 || !strings.Contains(out, `"error"`) || !strings.Contains(out, `"metadata"`) {
		t.Fatal(code, out, stderr)
	}
	batch := func(src, dst string, args ...string) int {
		t.Helper()
		flags := append([]string{"-metadata-batch", "-metadata-glob", "*.jpg", "-recursive", "-o", dst}, args...)
		_, stderr, code := runCLI(t, append(flags, src)...)
		if code != 0 {
			t.Log(stderr)
		}
		return code
	}
	edited, backup, restored := t.TempDir(), t.TempDir(), t.TempDir()
	if batch(dir, edited, "-set-title", "Küste") != 0 || batch(edited, backup, "-export-metadata-json") != 0 || batch(dir, restored, "-import-metadata-json", backup) != 0 {
		t.FailNow()
	}
	if batch(dir, restored, "-set-title", "overwrite") == 0 {
		t.Fatal("replaced existing output")
	}
	for _, name := range []string{"misnamed.jpg", "sub/a.jpg"} {
		m := cliMetadata(t, filepath.Join(restored, name))
		if !slices.Equal(m.Fields[metadata.Title], []string{"Küste"}) {
			t.Fatal(m.Fields)
		}
		if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(b, original) {
			t.Fatal("input overwritten")
		}
	}
	dst, redirect := t.TempDir(), t.TempDir()
	if os.Symlink(redirect, filepath.Join(dst, "sub")) == nil {
		if batch(dir, dst, "-set-title", "x") == 0 {
			t.Fatal("followed symlink")
		}
		if _, err := os.Stat(filepath.Join(redirect, "a.jpg")); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestXMPSidecars(t *testing.T) {
	path, _ := metadataPNG(t)
	out := filepath.Join(t.TempDir(), "out.png")
	run := func(ok bool, args ...string) {
		t.Helper()
		if _, msg, code := runCLI(t, args...); (code == 0) != ok {
			t.Fatalf("%v: %s (%d)", args, msg, code)
		}
	}
	run(true, "-set-title", "Küste", path)
	run(true, "-export-metadata-xmp", "-o", path+".xmp", path)
	run(false, "-export-metadata-xmp", "-o", path+".xmp", path)
	run(true, "-set-title", "other", path)
	run(false, "-import-metadata-xmp", "auto", path)
	run(true, "-import-metadata-xmp", "auto", "-xmp-conflict", "keep", "-o", out, path)
	if m := cliMetadata(t, out); m.Fields[metadata.Title][0] != "other" {
		t.Fatal(m.Fields)
	}
	run(true, "-import-metadata-xmp", "auto", "-xmp-conflict", "replace", path)
	if m := cliMetadata(t, path); m.Fields[metadata.Title][0] != "Küste" {
		t.Fatal(m.Fields)
	}
	dir := filepath.Dir(path)
	backup := t.TempDir()
	run(true, "-metadata-batch", "-export-metadata-xmp", "-o", backup, dir)
	run(true, "-metadata-batch", "-import-metadata-xmp", backup, "-o", t.TempDir(), dir)
	run(false, "-export-metadata-json", "-export-metadata-xmp", path)
}

func TestNativePVR(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "in.pvr")
	output := filepath.Join(dir, "out.pvr")
	patch := filepath.Join(dir, "patch.json")
	b := make([]byte, 60)
	for i, n := range map[int]uint32{0: 0x03525650, 8: 7, 24: 4, 28: 4, 32: 1, 36: 1, 40: 1, 44: 1} {
		binary.LittleEndian.PutUint32(b[i:], n)
	}
	copy(b[52:], "original")
	if err := os.WriteFile(input, b, 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		json string
		ok   bool
	}{
		{`[{"op":"remove","fourCC":1}]`, false},
		{`[{"op":"set","key":0}]`, false},
		{`[{"op":"set","fourCC":1,"key":7,"data":"YQ==","typo":1}]`, false},
		{`[{"op":"set","fourCC":1,"key":7,"data":"YQ=="}]`, true},
	} {
		if err := os.WriteFile(patch, []byte(test.json), 0600); err != nil {
			t.Fatal(err)
		}
		if _, msg, code := runCLI(t, "-native-metadata", patch, "-o", output, input); (code == 0) != test.ok {
			t.Fatal(msg, code)
		}
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.HasSuffix(got, b[52:]) {
		t.Fatal(err, got)
	}
	if out, msg, code := runCLI(t, "-pvr-blocks", output); code != 0 || !strings.Contains(out, "YQ==") {
		t.Fatal(out, msg)
	}
}
