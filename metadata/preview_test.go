package metadata

import "testing"

func TestSelectPreview(t *testing.T) {
	list := []PreviewInfo{
		{Type: PreviewThumbnail, Width: 5, Height: 5, Valid: new(false)},
		{Type: PreviewImage, Width: 10, Height: 10},
		{Type: PreviewThumbnail, Width: 40, Height: 10},
		{Type: PreviewThumbnail, Width: 30, Height: 20},
		{Type: PreviewThumbnail, Width: 30, Height: 20},
	}
	for _, tc := range []struct {
		kind                PreviewType
		width, height, want int
	}{
		{"", 0, 0, 1}, {PreviewThumbnail, 10, 10, 2}, {PreviewThumbnail, 10, 11, 3},
		{"", 100, 100, 3}, {PreviewIcon, 0, 0, -1}, {"", -1, 0, -1},
	} {
		i, err := SelectPreview(list, tc.kind, tc.width, tc.height)
		if i != tc.want || (err != nil) != (i < 0) {
			t.Fatalf("%+v: %d %v", tc, i, err)
		}
	}
}
