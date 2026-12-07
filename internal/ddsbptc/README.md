# DDS BC6H and BC7 block decoders

The block algorithms and tables come from dds-go v1.0.0, commit
6f170a5ed7d06dc24427a88b33303eabf94b053c. Picsetgo changes the package name and
exports the two block entry points for its DDS decoder.
[dds-go source](https://github.com/kaiser-chris/dds-go/tree/v1.0.0)

The BC6H bit layout originates in Pillow. The BC7 partition tables originate
in bcdec. The corresponding notices accompany this source.
[dds-go MIT](LICENSE.dds-go), [Pillow MIT-CMU](LICENSE.Pillow), [bcdec MIT](LICENSE.bcdec)
