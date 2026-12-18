// Package ani reads Windows animated cursor metadata and changes playback
// step durations under the registry key "ani".
//
// [Adapter] reports the RIFF ACON sequence in playback order. Each step
// has a source icon index, dimensions, a duration in 1/60 second ticks and
// a hotspot when available. Multiple steps can reference the same icon.
//
// Set [metadata.FrameDuration] with a zero-based [metadata.Change.Frame]
// to change one step. Omit Frame to change every step. Durations must fit
// whole ticks. The writer updates the default rate or a rate table while
// preserving the embedded ICO or CUR images. Loop edits and privacy cleanup
// are unavailable.
package ani
