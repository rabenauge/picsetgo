# Preview fixtures

These small synthetic fixtures come from the Mischmasch preview and Picture
Viewer regression suites. The 16 × 8 green JP2 and J2K samples were encoded
with FFmpeg from color 0x20c080 at 4:2:0. Their stored Y, Cb and Cr samples
are 134, 124 and 62. The 32 × 16 RGB samples were made with ImageMagick.
The NEF contains a small thumbnail and a larger red JPEG. The PSD declares
a large canvas with an independent 32 × 16 thumbnail. The 8 × 8 indexed
textures use separate palettes. GVR displays red, TEX0 green and Dreamcast
PVR blue. The synthetic PVRT fixture uses layout 5 and 32 bytes of 0x11.
Every pixel selects entry 1 of a two-entry BGRA8888 PVPL palette.
