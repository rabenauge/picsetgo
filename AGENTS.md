# PicSetGo

## Project focus

PicSetGo is primarily a library for loading and saving images and managing
metadata. Use these priorities to guide development and feature proposals.

- **Loading** – Support more image formats and variants. Pay attention to
  compatibility, load times and memory usage.
- **Saving** – Expand encoder support. When converting images, preserve
  image quality, bit depth, transparency and animation as far as the
  target format allows.
- **Metadata** – Support reading, writing, transferring and selectively
  removing metadata. When editing metadata, preserve the encoded image
  data and all untouched metadata whenever possible.

Keep the Go, CLI and WebAssembly interfaces consistent wherever practical.

Image editing is a low priority. Previews and necessary color conversions
are useful when they support loading or saving images. Filters, effects,
retouching and extensive color correction fall outside the project's
main focus.
