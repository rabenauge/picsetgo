# Windows cursor fixtures

Both files contain original Picsetgo test artwork distributed under the project
MIT license. The two 3 × 3 source images have transparent backgrounds. The
first has one opaque red pixel (234, 32, 14) at (1, 1). The second has one
opaque blue pixel (39, 101, 207) at (2, 1).

icotool 0.32.3 created each cursor with a 32-bit DIB and hotspot (1, 2):

```sh
icotool --create --cursor --bit-depth=32 -X 1 -Y 2 -o dot.cur dot.png
```

`dot.cur` contains the first image. `pointer.ani` wraps both CUR files in
a RIFF ACON animation with a `LIST fram`, a `seq ` table (1, 0, 1) and a
`rate` table (6, 12, 3 ticks at 60 Hz). GdkPixbuf independently displayed the
blue, red and blue pixels for 100, 200 and 50 milliseconds. The Go tests use
the files directly.
