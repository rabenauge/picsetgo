`progressive.jpg` is a synthetic 120 × 90 two-color image encoded with Pillow
in progressive mode. It exercises reduced previews, color, truncation and cancellation.

`separate.jpg` and `grouped.jpg` are synthetic 120 × 90 sequential JPEGs
with RGB (220, 40, 20) on the left and (20, 110, 210) on the right. Both use
libjpeg-turbo 2.1.5, quality 85 and 4:2:0 sampling. The first uses three
scans (Y, Cb, Cr). The second uses one Y scan followed by a combined Cb/Cr
scan. Every scan carries coefficients 0 through 63 with Ah and Al both zero.

`progressive-65-scans.jpg` is an 8 × 8 grayscale checkerboard made with libjpeg
at its default quality. Pixel values alternate between 32 and 224. The first
scan transmits DC with Al=1, the next 63 transmit AC bands 1 through 63
separately with Ah=Al=0, and the last refines DC with Ah=1, Al=0. The decoder
tests exercise both sides of the 64-scan preview limit.
