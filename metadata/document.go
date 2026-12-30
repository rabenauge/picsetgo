package metadata

// DocumentMetadata describes the selected canvas and the containing document.
// Resolution is in pixels per inch. Zero means unknown. PageNames follows
// native page or part order. Layers are in traversal order with group depth.
type DocumentMetadata struct {
	Width        int         `json:"width,omitempty"`
	Height       int         `json:"height,omitempty"`
	XResolution  float64     `json:"xResolution,omitempty"`
	YResolution  float64     `json:"yResolution,omitempty"`
	HasComposite *bool       `json:"hasComposite,omitempty"`
	HasThumbnail *bool       `json:"hasThumbnail,omitempty"`
	PageNames    []string    `json:"pageNames,omitempty"`
	LayerCount   *int        `json:"layerCount,omitempty"` // Excludes groups.
	Layers       []LayerInfo `json:"layers,omitempty"`
}

// LayerInfo describes one layer or group. Opacity ranges from zero to one.
// Depth zero denotes a top-level entry. BlendMode uses the native spelling.
type LayerInfo struct {
	Name      string   `json:"name,omitempty"`
	BlendMode string   `json:"blendMode,omitempty"`
	Group     bool     `json:"group,omitempty"`
	Depth     int      `json:"depth"`
	Visible   *bool    `json:"visible,omitempty"`
	Opacity   *float64 `json:"opacity,omitempty"`
}

// PreviewType identifies the stored representation.
type PreviewType string

const (
	PreviewThumbnail PreviewType = "thumbnail"
	PreviewImage     PreviewType = "preview"
	PreviewMipmap    PreviewType = "mipmap"
	PreviewIcon      PreviewType = "icon"
)
