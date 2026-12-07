# PSD and PSB reference swatches

These two original fixtures are distributed under the Picsetgo MIT license.
They contain the same 3 × 2, opaque, 16-bit RGB image. For zero-based coordinates
`(x,y)`, the samples are `10001*x + 503*y`, `107*x + 21123*y` and
`9001*(x+y)`. The source was a binary PPM with max value 65535 and big-endian
samples. ImageMagick 7.1.1-43 Q16 wrote the files independently of Picsetgo.

```sh
magick source.ppm -strip -type TrueColor -depth 16 -compress RLE psd:swatches.psd
magick source.ppm -strip -type TrueColor -depth 16 -compress RLE psb:swatches.psb
```

The Go tests read the committed files directly. The formula above is their
pixel oracle. Additional synthetic PSDs, PSBs, resource blocks, thumbnails
and compression vectors are generated or embedded in the Go tests under the
same license. The separate psd-tools corpus used for development comparisons
is available from its upstream repository.
