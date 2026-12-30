#!/usr/bin/env bash
# Build the optional photo and texture corpus once, outside the timed loop.
set -euo pipefail
out=${1:-build/benchmarks/large}
source=${BENCH_PHOTO:-/usr/share/digikam/about/images/body-background.jpg}
if [[ ! -r "$source" ]]; then
    echo "Set BENCH_PHOTO to a local landscape photograph (at least 6000 x 4000)." >&2
    exit 1
fi
read -r width height < <(magick identify -ping -format '%w %h\n' "$source")
if ((width<6000 || height<4000)); then
    echo 'BENCH_PHOTO must be at least 6000 x 4000.' >&2
    exit 1
fi
mkdir -p "$out"
if [[ -n $(ls -A "$out") ]]; then
    echo "Choose an empty LARGE_DIR for new fixtures." >&2
    exit 1
fi
export MAGICK_THREAD_LIMIT=1
photo() {
    local size=$1
    shift
    magick "$source" -gravity center -crop "${size}+0+0" +repage -strip -colorspace sRGB -depth 8 "$@"
}
for dims in 3840x2160 4000x3000 6000x4000; do
    photo "$dims" -sampling-factor 4:2:0 -quality 85 -interlace none -write "$out/jpeg-$dims.jpg" \
        -interlace plane "$out/progressive-$dims.jpg"
done
photo 3840x2160 -define webp:lossless=true "$out/webp-4k.webp"
photo 3840x2160 PNG24:- | magick png:- -define png:exclude-chunk=date,time -set comment "PicSetGo benchmark" "PNG24:$out/rgb-metadata-4k.png"
photo 3840x2160 -quality 100 "$out/photo-4k.jp2"
photo 3840x2160 -quality 100 "$out/photo-4k.j2k"
# An alpha ramp covers every opacity including fully transparent RGB.
photo 4000x4000 \( -size 4000x4000 gradient:black-white \) \
    -compose CopyOpacity -composite -depth 8 -strip "PNG32:$out/texture-rgba.png"
magick "$out/texture-rgba.png" -define dds:compression=dxt5 -define dds:mipmaps=0 "$out/texture-dxt5.dds"
photo 1280x720 "PNG24:$out/encode-photo.png"
magick "$out/texture-rgba.png" -resize '1024x1024!' -strip "PNG32:$out/encode-alpha.png"
(cd "$out" && sha256sum -- *.jpg *.jp2 *.j2k *.png *.webp *.dds > SHA256SUMS)
