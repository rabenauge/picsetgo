package winicon

import (
	"encoding/binary"
	"image"
	"testing"
)

func TestUnreadableAliasedEntryIsInspectedOnce(t *testing.T) {
	// The first two entries address the same truncated 2x2 DIB.
	// The third points at a valid 1x1 DIB header.
	const count = 3
	const payload = 6 + 16*count
	data := make([]byte, payload+4+40)
	data[2], data[4] = 2, count
	for i := 0; i < 2; i++ {
		dir := data[6+16*i:]
		dir[0], dir[1] = 2, 2
		binary.LittleEndian.PutUint32(dir[8:], 4)
		binary.LittleEndian.PutUint32(dir[12:], payload)
	}
	dir := data[6+16*2:]
	dir[0], dir[1] = 1, 1
	binary.LittleEndian.PutUint32(dir[8:], 40)
	binary.LittleEndian.PutUint32(dir[12:], payload+4)
	data[payload] = 40
	dib := data[payload+4:]
	dib[0], dib[4], dib[8], dib[12], dib[14] = 40, 1, 2, 1, 24

	var attempts []int
	selected, err := selectEntry(data, func(e entry) (image.Config, error) {
		attempts = append(attempts, e.index)
		return decodeConfig(e)
	})
	if err != nil || selected.index != 2 || len(selected.warnings) == 0 {
		t.Fatalf("entry %d, warnings %v, error %v", selected.index, selected.warnings, err)
	}
	if len(attempts) != 2 || attempts[0] != 0 || attempts[1] != 2 {
		t.Fatalf("attempted directory entries %v", attempts)
	}
}
