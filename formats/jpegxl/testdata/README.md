# JPEG XL test fixtures

The two synthetic lossless files use 51×41 source PNGs. `rgba8` contains
nonopaque pixels and hidden RGB. `gray16` exercises more than eight bits.
The original PNGs are the pixel references. FFmpeg with libjxl 0.11.2 encoded
both with `-c:v libjxl -distance 0 -effort 5`.

`lossy.jxl` uses the same RGB pattern as `rgba8` without alpha, with
`-c:v libjxl -distance 1.5 -effort 5`. Its PNG reference comes from
`djxl --bits_per_sample=8`. The test allows two 8-bit levels of numerical
difference per channel. The maximum observed difference was one level.

`gray16-rotated.jxl` uses an EXIF orientation of 6 in the source PNG and
gojxl v0.2.0's lossless encoder. The test compares every output pixel with
the rotated source grayscale. `alpha-premultiplied.jxl` comes from the
official conformance corpus at commit `b1d0f990b03e57bf6d137c365cd5dc8b470b9191`.
The test checks the Go-associated output at a point where double
multiplication by alpha would darken the image.
[Associated alpha vector](https://github.com/libjxl/conformance/tree/b1d0f990b03e57bf6d137c365cd5dc8b470b9191/testcases/alpha_premultiplied)

The synthetic input recipes, for coordinates starting at zero, use RGB
`(5*x + 15*y + x*y, 11*x + 9*y + x*y, 17*x - 11*y + 3*x*y)`
and alpha `17*x - 5*y + 4*x*y` modulo 256. Grayscale samples use
`1801*x + 2579*y + 403*x*y` modulo 65536.

Go runs the tests against these stored inputs and reference samples.
