package picsetgo

import (
	"github.com/rabenauge/picsetgo/metadata"
)

// embeddedPreviews lists only entries with a collection decoder. Keys are
// collection indices. Metadata readers can describe additional stored images.
func (c *Collection) embeddedPreviews() []metadata.PreviewInfo {
	entries := c.Entries()
	previews := make([]metadata.PreviewInfo, len(entries))
	for i, e := range entries {
		var kind metadata.PreviewType
		switch e.Kind {
		case EntryPreview:
			kind = metadata.PreviewImage
			if e.Format == "jpeg" || e.Format == "psd" || e.Format == "psb" || e.Name == "thumbnail" {
				kind = metadata.PreviewThumbnail
			}
		case EntryIcon:
			kind = metadata.PreviewIcon
		case EntryMipLevel:
			kind = metadata.PreviewMipmap
		default:
			continue
		}
		previews[i] = metadata.PreviewInfo{Format: e.Format, Type: kind, Source: e.Name, Width: e.Width, Height: e.Height, Orientation: e.Orientation}
	}
	return previews
}

// SelectPreview chooses a decodable collection entry by role and stored size.
// Use DecodeWithLimits or Preview with the returned entry's Index.
func (c *Collection) SelectPreview(kind metadata.PreviewType, width, height int) (EntryInfo, error) {
	i, err := metadata.SelectPreview(c.embeddedPreviews(), kind, width, height)
	if err != nil {
		return EntryInfo{}, err
	}
	return c.Info(i)
}

// DecodeEmbedded selects and decodes one embedded image without substituting
// the main image. A successful decode marks the returned descriptor valid.
func (c *Collection) DecodeEmbedded(kind metadata.PreviewType, width, height int, limits DecodeLimits) (*Image, metadata.PreviewInfo, error) {
	list := c.embeddedPreviews()
	i, err := metadata.SelectPreview(list, kind, width, height)
	if err != nil {
		return nil, metadata.PreviewInfo{}, err
	}
	p := list[i]
	img, err := c.DecodeWithLimits(i, limits)
	if err == nil {
		p.Valid = new(true)
	}
	return img, p, err
}
