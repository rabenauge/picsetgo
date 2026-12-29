package picsetgo

func init() {
	// Keep these available even when no decoder packages are imported.
	for _, encoder := range []Encoder{pngEncoder{}, gifEncoder{}, apngEncoder{}} {
		if err := RegisterEncoder(encoder); err != nil {
			panic(err)
		}
	}
}

// EncodePNG encodes a decoded image as PNG bytes, using its primary image.
func EncodePNG(img *Image) ([]byte, error) {
	return EncodeBytes(img, "png", nil)
}

// EncodeGIF encodes a decoded image as GIF bytes. If the image contains
// animation frames, an animated GIF is produced.
func EncodeGIF(img *Image) ([]byte, error) {
	return EncodeBytes(img, "gif", nil)
}

// EncodeDataURL encodes a decoded image as a browser-friendly PNG data URL.
func EncodeDataURL(img *Image) (string, error) {
	return EncodeDataURLAs(img, "png", nil)
}

// EncodeGIFDataURL encodes a decoded image as a browser-friendly GIF data URL.
func EncodeGIFDataURL(img *Image) (string, error) {
	return EncodeDataURLAs(img, "gif", nil)
}

// FileToDataURL is handy for Wails or quick UI integrations.
func FileToDataURL(path string) (string, error) {
	img, err := DecodeFile(path)
	if err != nil {
		return "", err
	}
	return EncodeDataURL(img)
}
