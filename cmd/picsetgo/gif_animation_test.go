package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCLIInfoJSONGIFPlaybackMetadata(t *testing.T) {
	input := filepath.Join("..", "..", "testimgs", "gif", "disposal-opaque.gif")
	stdout, stderr, code := runCLI(t, "-info-json", input)
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	var info struct {
		Format     string
		Width      int
		Height     int
		FrameCount int
		Meta       struct {
			Disposal        []int
			LoopCount       int
			BackgroundIndex int
			GlobalPalette   []struct{ R, G, B, A uint8 }
		}
	}
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatal(err)
	}
	if info.Format != "gif" || info.Width != 4 || info.Height != 3 || info.FrameCount != 4 {
		t.Fatalf("image info=%+v", info)
	}
	if !reflect.DeepEqual(info.Meta.Disposal, []int{1, 3, 2, 1}) || info.Meta.LoopCount != 2 || info.Meta.BackgroundIndex != 2 {
		t.Fatalf("playback metadata=%+v", info.Meta)
	}
	if len(info.Meta.GlobalPalette) != 4 || info.Meta.GlobalPalette[2] != (struct{ R, G, B, A uint8 }{20, 210, 40, 255}) {
		t.Fatalf("global palette=%v", info.Meta.GlobalPalette)
	}
}
