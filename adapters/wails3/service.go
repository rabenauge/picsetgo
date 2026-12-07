// Package wails3 contains a small service type that can be bound in a Wails app.
// It intentionally has no Wails dependency; bind GfxService using your Wails3 app setup.
package wails3

import "github.com/rabenauge/picsetgo"

type GfxService struct{}

// LoadImage returns the image as a PNG data URL suitable for <img src="...">.
func (GfxService) LoadImage(path string) (string, error) {
	return picsetgo.FileToDataURL(path)
}
