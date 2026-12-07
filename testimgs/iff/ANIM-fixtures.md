# Original ANIM-5 fixtures

`anim5_opaque.iff` and `anim5_transparent.iff` are hand-constructed synthetic
files made for picsetgo's tests. They were not downloaded or produced by a
third-party animation program. Both contain three 8x2 frames with one colored
pixel per row moving from column 0 to 1 to 2. Colors are `(200,50,100)` in the
first two frames and `(25,75,225)` in the third, via a CMAP change. ANHD times
are 12, 6 and 3 ticks, corresponding to GIF delays of 20, 10 and 5 centiseconds.
The transparent variant marks palette index zero transparent; the opaque
variant uses black for index zero. Delta frames use interleave 1.

Run this script from the repository root to regenerate both files:

```python
from pathlib import Path
import struct

def chunk(tag, payload):
    return tag.encode() + struct.pack('>I', len(payload)) + payload + (b'\0' if len(payload) % 2 else b'')

def form(kind, *chunks):
    payload = kind.encode() + b''.join(chunks)
    return b'FORM' + struct.pack('>I', len(payload)) + payload

def anhd(operation, ticks):
    data = bytearray(40)
    data[0] = operation
    struct.pack_into('>I', data, 14, ticks)
    data[18] = 1
    return chunk('ANHD', data)

def delta(value):
    data = bytearray(64)
    struct.pack_into('>I', data, 0, 64)
    data.extend([1, 0x82, value, value, 0])
    return chunk('DLTA', data)

for name, masking in [('opaque', 0), ('transparent', 2)]:
    bmhd = struct.pack('>HHhhBBBBHBBhh', 8, 2, 0, 0, 1, masking, 0, 0, 0, 1, 1, 8, 2)
    first = form('ILBM', chunk('BMHD', bmhd), anhd(0, 12),
                 chunk('CMAP', bytes([0, 0, 0, 200, 50, 100])),
                 chunk('BODY', bytes([0x80, 0, 0x80, 0])))
    second = form('ILBM', anhd(5, 6), delta(0x40))
    third = form('ILBM', anhd(5, 3),
                 chunk('CMAP', bytes([0, 0, 0, 25, 75, 225])), delta(0x20))
    Path(f'testimgs/iff/anim5_{name}.iff').write_bytes(form('ANIM', first, second, third))
```

Layout follows the [Amiga ANIM specification](https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations).
