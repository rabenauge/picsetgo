// Package cameraraw inspects camera RAW files under the read-only registry
// key "cameraraw".
//
// [Adapter] reports the detected family in Variant, sensor dimensions when
// known, capture settings and a list of embedded previews. Preview dimensions
// and orientation describe the stored images. Inspection can succeed even
// when no usable preview exists. It does not develop sensor data or decode
// preview pixels.
//
// The zero value uses content detection. For Hasselblad 3FR, supply the
// family explicitly with Adapter{Family: "3fr"} and use the explicit key.
// The adapter can retain native EXIF, XMP, IPTC and ICC data. Its normalized
// fields include selected camera, GPS, comment and license information.
package cameraraw
