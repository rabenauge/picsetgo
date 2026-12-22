package picsetgo

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"reflect"
	"slices"
	"sync"
	"testing"
)

type testEncoder struct {
	info   ExportFormatInfo
	encode func(io.Writer, *Image, any) error
}

func (e *testEncoder) FormatInfo() ExportFormatInfo { return e.info }
func (e *testEncoder) Encode(w io.Writer, img *Image, opts any) error {
	return e.encode(w, img, opts)
}

func encoderInfo(name string) ExportFormatInfo {
	return ExportFormatInfo{FormatInfo: FormatInfo{
		Format: name, Extensions: []string{"." + name}, MimeTypes: []string{"image/x-" + name},
	}}
}

func isolatedEncoders(t *testing.T) {
	t.Helper()
	encoderMu.Lock()
	oldEntries, oldExtensions, oldNames := encoders, encoderExtensions, encoderNames
	encoders, encoderExtensions, encoderNames = nil, nil, nil
	encoderMu.Unlock()
	t.Cleanup(func() {
		encoderMu.Lock()
		encoders, encoderExtensions, encoderNames = oldEntries, oldExtensions, oldNames
		encoderMu.Unlock()
	})
}

func TestEncoderRegistrationMetadataOwnership(t *testing.T) {
	isolatedEncoders(t)
	e := &testEncoder{info: encoderInfo("Custom")}
	e.info.Extensions = []string{".CUSTOM", "alt"}
	if err := RegisterEncoder(e); err != nil {
		t.Fatal(err)
	}
	e.info.Extensions[0] = ".changed"
	e.info.MimeTypes[0] = "image/changed"
	info, err := ExportFormat(" CUSTOM ")
	if err != nil || info.Format != "custom" || !slices.Equal(info.Extensions, []string{".custom", ".alt"}) || info.MimeTypes[0] != "image/x-custom" {
		t.Fatalf("metadata=%+v, %v", info, err)
	}
	info.Extensions[0], info.MimeTypes[0] = ".broken", "image/broken"
	infos := RegisteredExportFormatInfos()
	infos[0].Extensions[0] = ".broken-too"
	infos[0].MimeTypes[0] = "image/broken-too"
	names := RegisteredExportFormats()
	names[0] = "broken"
	for _, ext := range []string{".CUSTOM", "custom", ".alt", " ALT "} {
		info, err := ExportFormatByExtension(ext)
		if err != nil || info.Format != "custom" || info.Extensions[0] != ".custom" || info.MimeTypes[0] != "image/x-custom" {
			t.Fatalf("lookup %q: %+v, %v", ext, info, err)
		}
	}
	if got := RegisteredExportFormats(); !slices.Equal(got, []string{"custom"}) {
		t.Fatal(got)
	}
}

func TestEncoderRegistrationRejectsInvalidMetadataAndCollisions(t *testing.T) {
	isolatedEncoders(t)
	if err := RegisterEncoder(&testEncoder{info: encoderInfo("taken")}); err != nil {
		t.Fatal(err)
	}
	before := RegisteredExportFormatInfos()
	var nilEncoder *testEncoder
	for _, tc := range []struct {
		name    string
		encoder Encoder
	}{
		{"nil", nil}, {"typed nil", nilEncoder},
		{"empty name", &testEncoder{info: encoderInfo("")}},
		{"path name", &testEncoder{info: encoderInfo("../bad")}},
		{"missing extension", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", MimeTypes: []string{"image/new"}}}}},
		{"missing mime", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{".new"}}}}},
		{"invalid mime", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{".new"}, MimeTypes: []string{"bad\r\nmime"}}}}},
		{"mime parameters", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{".new"}, MimeTypes: []string{"image/new; charset=utf-8"}}}}},
		{"invalid extension", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{"../bad"}, MimeTypes: []string{"image/new"}}}}},
		{"duplicate name", &testEncoder{info: encoderInfo("TAKEN")}},
		{"duplicate extension", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{".new", ".TAKEN"}, MimeTypes: []string{"image/new"}}}}},
		{"duplicate own extension", &testEncoder{info: ExportFormatInfo{FormatInfo: FormatInfo{Format: "new", Extensions: []string{".new", "NEW"}, MimeTypes: []string{"image/new"}}}}},
		{"partial without alpha", &testEncoder{info: ExportFormatInfo{FormatInfo: encoderInfo("new").FormatInfo, SupportsPartialAlpha: true}}},
		{"negative bit depth", &testEncoder{info: ExportFormatInfo{FormatInfo: encoderInfo("new").FormatInfo, MaxBitDepth: -1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := RegisterEncoder(tc.encoder); err == nil {
				t.Fatal("registration succeeded")
			}
			if got := RegisteredExportFormatInfos(); !reflect.DeepEqual(before, got) {
				t.Fatalf("failed registration changed registry: %+v", got)
			}
			if _, err := ExportFormatByExtension(".new"); err == nil {
				t.Fatal("failed registration leaked extension")
			}
		})
	}
}

func TestConcurrentEncoderRegistrationAndExport(t *testing.T) {
	isolatedEncoders(t)
	img := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	if err := RegisterEncoder(&testEncoder{info: encoderInfo("stable"), encode: func(w io.Writer, got *Image, _ any) error {
		// Reentrant registry use must not deadlock or hold a read lock across a callback.
		RegisteredExportFormatInfos()
		_, err := io.WriteString(w, "encoded")
		return err
	}}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Go(func() {
			for i := 0; i < 12; i++ {
				name := fmt.Sprintf("extra-%d-%d", worker, i)
				if err := RegisterEncoder(&testEncoder{info: encoderInfo(name)}); err != nil {
					t.Error(err)
				}
				var buf bytes.Buffer
				if err := Encode(&buf, img, "stable", nil); err != nil || buf.String() != "encoded" {
					t.Errorf("export=%q,%v", buf.String(), err)
				}
				if _, err := ExportFormatByExtension("stable"); err != nil {
					t.Error(err)
				}
				RegisteredExportFormats()
				if c, ok := LookupCodecCapabilities(name); !ok || !c.CanEncode {
					t.Errorf("missing encoder after registration: %+v", c)
				}
			}
		})
	}
	wg.Wait()
	if got := len(RegisteredExportFormats()); got != 97 {
		t.Fatalf("lost registrations: %d", got)
	}
}
