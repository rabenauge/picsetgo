# Camera RAW reference images

The optional corpus contains 20 original images covering 18 RAW file extensions
and uses about 297 MiB. The manifest records the original URL, license,
SHA-256, camera model, IFD0 orientation where available, and separate
references for the largest preview and smallest thumbnail. RAW PIXLS.US
publishes the SHA-256 and license for each original. The Mamiya ZD entry uses
CC BY-NC-SA 4.0. All other entries use CC0. [Source index](https://raw.pixls.us/json/getrepository.php) · [Manifest](references.json)

## Reproducing the comparisons

From the repository root, use Python 3.11+ to download the originals to a
directory outside the repository. The Go tests run offline once the originals
are available.

```sh
python3 testimgs/cameraraw/corpus.py /tmp/picsetgo-rawrefs --download
PICSETGO_RAW_CORPUS=/tmp/picsetgo-rawrefs go test -count=1 -run TestCameraReference ./formats/cameraraw
```

To repeat the independent byte extractions, install ExifTool 13.36 or use the
`exiftool` Perl script from its source archive. This step verifies each
original, the size and SHA-256 of both extractions, and the original byte range
when the tag contains an unmodified embedded image. [ExifTool 13.36](https://github.com/exiftool/exiftool/releases/tag/13.36)

```sh
python3 testimgs/cameraraw/corpus.py /tmp/picsetgo-rawrefs --exiftool /path/to/exiftool
```

For JPEG and TIFF entries the extraction command is
`exiftool -b -GROUP:TAG original.raw > reference`, with the group and tag
from the manifest. ExifTool constructs TIFF wrappers for several uncompressed
previews. It also restores the JPEG start marker for the Epson R-D1. For the
Mamiya ZD the script uses ExifTool's strip offset, byte count and geometry to
read each uncompressed RGB page. The Hasselblad H3D uses the explicit
`3fr` family hint because FFF shares its TIFF structure.

For each extraction, `rgbaSha256` hashes every row in stored order after Go
JPEG or TIFF decoding and `image/draw` conversion to RGBA8. Direct RGB strips
receive an opaque alpha channel. The Go tests compare every output pixel
through that hash. `meanRGB` records four independent RGB means in reading
order, one per quadrant. Pillow 11.1.0 (libjpeg-turbo 2.1.5) decoded the references, converted them
to RGB and rounded each channel mean to the nearest integer. The test allows a
difference of two on the 0–255 scale for codec-dependent rounding. Neither
reference path applies EXIF orientation or ICC transforms.

## In-repository fixture

`nikon-d2h.nef.gz` retains the full byte layout of the CC0 Nikon D2H original,
including its real MakerNote JPEG and uncompressed TIFF thumbnail. The only
change replaces the compressed CFA strip at offset 174684, length 3061333,
with zeros. The resulting 3236017-byte file has SHA-256
`3c19e66d392f788ad5d3853a96e42cbc228c00ed163c45d03111ce2baa73fe7a`.
The regular test suite uses the same preview references as the complete original.
[Nikon D2H source](https://raw.pixls.us/getfile.php/5227/nice/Nikon%20-%20D2H%20-%2012bit%2012bit%20compressed%20%28Lossy%20%28type%201%29%29%20%283:2%29.NEF) · [CC0](https://creativecommons.org/publicdomain/zero/1.0/)

```python
import gzip
from pathlib import Path

original = Path("/tmp/picsetgo-rawrefs/sample.nef").read_bytes()
fixture = original[:174684] + bytes(3061333)
Path("nikon-d2h.nef.gz").write_bytes(gzip.compress(fixture, compresslevel=9, mtime=0))
```

The unmodified Mamiya ZD records orientation 6 on a portrait-shaped stored
preview. Two derived test cases edit orientation fields in memory. The Nikon
D2H case sets its outer orientation to 2 (horizontal mirror). The Panasonic LX7
case sets its outer orientation to 6 while the preview JPEG retains 1. Both
cases compare the decoded pixels to the original, stored-orientation reference.
