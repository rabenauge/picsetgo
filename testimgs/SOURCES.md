# Sources of formerly ignored image fixtures

These files were listed in `.gitignore` until October 2026. Where found, the
links below identify matching upstream filenames and published license
information. A matching name and size alone do not establish byte identity or
redistribution rights for the local copy.

| Local file | Candidate source | Published license information |
| --- | --- | --- |
| `iff/24.iff` (326334 bytes) | [Sembiance ILBM collection](https://sembiance.com/fileFormatSamples/image/iffILBM/) | None found for this image |
| `iff/ANIMALS.IFF` (16814 bytes) | [Sembiance ILBM collection](https://sembiance.com/fileFormatSamples/image/iffILBM/) | None found for this image |
| `netpbm/apollonian_gasket.ascii.pgm` | [Burkardt PGMA collection](https://people.sc.fsu.edu/~jburkardt/data/pgma/pgma.html) | The collection states GNU LGPL for its data files |
| `atari8scr/ATASCII.SCR` (960 bytes) | [RECOIL describes the Atari 8-bit Mad Studio GR0/ASC/SCR format](https://recoil.sourceforge.net/formats.html), but does not identify this file | Original and license unknown |
| `netpbm/blackbuck.ascii.ppm` | [Burkardt PPMA collection](https://people.sc.fsu.edu/~jburkardt/data/ppma/ppma.html) | The collection states GNU LGPL for its data files |
| `netpbm/columns.ascii.pgm` | [Burkardt PGMA collection](https://people.sc.fsu.edu/~jburkardt/data/pgma/pgma.html) | The collection states GNU LGPL for its data files |
| `netpbm/netpbm.ppm` (6925 bytes) | `icon/netpbm.ppm` in the [Netpbm source archive](https://sourceforge.net/projects/netpbm/files/super_stable/10.86.51/netpbm-10.86.51.tgz/download); the [archive file list](https://fossies.org/linux/misc/netpbm-10.86.51.tgz/index_ap.html) shows the matching size | [Netpbm has file-specific licenses](https://netpbm.sourceforge.net/); the license for this icon is not established here |
| `P01504.lbm` (not present locally) | [Sembiance ILBM collection](https://sembiance.com/fileFormatSamples/image/iffILBM/) | None found for this image |
| `iff/Tie.iff` (220124 bytes) | [Sembiance IFF ANIM collection](https://sembiance.com/fileFormatSamples/video/iffANIM/) | None found for this animation |
| `netpbm/washington.ascii.pbm` | [Burkardt PBMA collection](https://people.math.sc.edu/Burkardt/data/pbma/pbma.html) | The collection states GNU LGPL for its data files |

The Sembiance and Netpbm links establish candidate download locations, not a
license for the individual artwork. Before committing those files, confirm the
rights with their authors or replace them with fixtures whose redistribution
terms are documented. The origin and rights for `atari8scr/ATASCII.SCR` remain unknown.

## Camera RAW previews

The Nikon D2H fixture is a sensor-redacted derivative of RAW PIXLS.US sample
`sample.nef`, distributed under CC0. The external references have individual
source URLs, licenses, and SHA-256 digests in the manifest. The Mamiya ZD image
is referenced under CC BY-NC-SA 4.0 and lives in the optional external corpus.
[Camera fixture provenance and verification](cameraraw/README.md) · [Per-file manifest](cameraraw/references.json)
