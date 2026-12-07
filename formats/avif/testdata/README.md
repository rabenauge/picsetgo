# Caller-limit precision fixture

hdr64.avif is an authored 64x64 high-bit-depth AVIF input retained from the
prior caller-limit regression work. It checks a real NRGBA64 result and the
conservative raster-byte allowance. It is not a color-management, HDR-display
or browser-pixel oracle. No expected pixels are derived from the decoder.
SHA256: 49af152e86139e93555e299bd549685a7dbfe9e39de1d023f4bc1bafcceed7f4
