package cameraraw

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRAFFollowsHeaderSections(t *testing.T) {
	p := rawJPEG(t, 16, 9)
	b := make([]byte, 148)
	copy(b, "FUJIFILMCCD-RAW ")
	copy(b[28:], "X-A2")
	binary.BigEndian.PutUint32(b[84:88], 148)
	binary.BigEndian.PutUint32(b[88:92], uint32(len(p)))
	binary.BigEndian.PutUint32(b[92:96], uint32(148+len(p)))
	binary.BigEndian.PutUint32(b[96:100], 12)
	b = append(b, p...)
	b = append(b, rawWords(1, 0x1000004, 3264<<16|4928)...)
	s := containerSource(b)
	f, err := identifyOther(s)
	if f != "raf" || err != nil {
		t.Fatalf("identify = %q, %v", f, err)
	}
	d, err := parseOther(s, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.candidates) != 1 || d.meta["model"] != "X-A2" || d.meta["sensorWidth"] != 4928 || d.meta["sensorHeight"] != 3264 {
		t.Fatalf("document = %+v", d)
	}
	c := d.candidates[0]
	if !bytes.Equal(b[c.offset:c.offset+c.length], p) {
		t.Fatal("wrong JPEG payload")
	}
}
func TestRAFRejectsPreviewOverlappingSensorSection(t *testing.T) {
	b := make([]byte, 200)
	copy(b, "FUJIFILMCCD-RAW ")
	copy(b[84:], rawWords(128, 40, 0, 0, 160, 40))
	d, err := parseOther(containerSource(b), "raf")
	if err == nil && len(d.candidates) != 0 {
		t.Fatal("overlapping sensor region was offered as a preview")
	}
}
