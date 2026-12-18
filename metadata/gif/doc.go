// Package gif inspects and edits GIF87a and GIF89a metadata under the
// registry key "gif".
//
// [Adapter] reports palette and transparency information and playback
// timing. Frame delays must fit whole hundredths of a second. LoopCount
// counts complete plays, including the first, with zero meaning infinite
// playback. Pixel aspect ratios must fit the GIF header's 1/64 steps.
//
// Each textual Comment Extension supplies one document-level value, even
// between frames. New comments accept printable ASCII, tab, CR and LF.
// Non-text blocks appear in Native and survive ordinary edits. Use
// [Adapter.Sanitize] with [metadata.RemoveComments] to remove both kinds.
package gif
