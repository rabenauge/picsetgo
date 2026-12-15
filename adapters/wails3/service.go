// Package wails3 provides a [GfxService] that a Wails 3 application can
// bind to load local images as PNG data URLs. Import the desired PicSetGo
// codecs in the application, for example [github.com/rabenauge/picsetgo/formats/all].
// The service itself has no Wails dependency.
package wails3

import "github.com/rabenauge/picsetgo"

// GfxService exposes local image loading to a Wails application.
type GfxService struct{}

// LoadImage returns the image as a PNG data URL suitable for <img src="...">.
func (GfxService) LoadImage(path string) (string, error) {
	return picsetgo.FileToDataURL(path)
}
