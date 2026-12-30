#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

format_names() {
    sed -n 's|^[[:space:]]*_ "github.com/rabenauge/picsetgo/formats/\([a-z0-9]*\)"$|\1|p' formats/all/all.go
}

selected_formats() {
    requested=${FORMATS:-}
    case "$requested" in
        '') return ;;
        ,*|*,|*,,*|*[!a-z0-9,]*)
            printf '%s\n' 'FORMATS must be a comma-separated list of names from make help.' >&2
            return 2 ;;
    esac

    available=$(format_names)
    saved_ifs=$IFS
    IFS=,
    set -- $requested
    IFS=$saved_ifs
    for name do
        if ! printf '%s\n' "$available" | grep -Fxq "$name"; then
            printf 'Unknown format "%s". See make help for the available formats.\n' "$name" >&2
            return 2
        fi
    done

    # Keep the registry's order for matching and for the output directory.
    selection=
    for name in $available; do
        case ",$requested," in
            *",$name,"*) selection="${selection:+$selection,}$name" ;;
        esac
    done
    printf '%s\n' "$selection"
}

# Build only the metadata adapters for the selected format packages. Some
# formats share an adapter package or expose more than one registry key.
metadata_adapters() {
    printf 'package all\n\nimport (\n\t"github.com/rabenauge/picsetgo/metadata"\n'
    packages=,
    entries=
    for name in $(printf '%s' "$selection" | tr ',' ' '); do
        pkg=$name
        entry="$name.Adapter{}"
        case "$name" in
            artstudio|degas|doodle|koala|macpaint|neochrome|atari8scr|zxspectrum)
                case "$name" in
                    atari8scr) key=atari8-scr ;;
                    zxspectrum) key=zxspectrum-scr ;;
                    *) key=$name ;;
                esac
                pkg=retro; entry="retro.Adapter{Format:\"$key\"}" ;;
            iff) entry='iff.Adapter{}, iff.MayaAdapter{}' ;;
            cur) pkg=ico; entry='ico.Adapter{Cursor:true}' ;;
            krita|openraster) pkg=layered; entry="layered.Adapter{Format:\"$name\"}" ;;
            gtx) pkg=texture; entry='texture.GTXAdapter{}' ;;
            xtx) pkg=texture; entry='texture.XTXAdapter{}' ;;
            gxt) pkg=texture; entry='texture.GXTAdapter{}' ;;
            ctpk) pkg=texture; entry='texture.CTPKAdapter{}' ;;
            gnf) pkg=texture; entry='texture.GNFAdapter{}' ;;
            bntx) pkg=texture; entry='texture.BNTXAdapter{}' ;;
            astc|basis|bclim|bflim|txtr|blp|bti|gim|gvr|pkm|pvr|tex0|tim|tim2|tpl|vtf|xvr)
                pkg=texture; entry="texture.Adapter{Format:\"$name\"}" ;;
            avif) pkg=heif; entry='heif.Adapter{}' ;;
            heic) pkg=heif; entry='heif.Adapter{Format:"heic"}, heif.Adapter{Format:"heif"}' ;;
            jpeg2000) entry='jpeg2000.Adapter{}, jpeg2000.CodestreamAdapter{}' ;;
            ktx1) pkg=ktx; entry='ktx.Adapter{}' ;;
            ktx2) pkg=ktx; entry='ktx.Adapter{Version:ktx.Version2}' ;;
            *) [ -d "metadata/$pkg" ] || continue ;;
        esac
        case "$packages" in
            *,"$pkg",*) ;;
            *) printf '\t"github.com/rabenauge/picsetgo/metadata/%s"\n' "$pkg"
               packages="$packages$pkg," ;;
        esac
        entries="$entries$entry,"
    done
    printf ')\n\nvar adapters = []metadata.CapabilityProvider{%s}\n' "$entries"
}

command=$1
shift
case "$command" in
    list)
        format_names
        ;;
    directory)
        selection=$(selected_formats)
        if [ -z "$selection" ]; then
            printf '%s\n' "$1"
        else
            printf '%s/formats/%s\n' "$1" "$selection"
        fi
        ;;
    build)
        selection=$(selected_formats)
        go_cmd=${GO:-go}
        if [ -z "$selection" ]; then
            exec "$go_cmd" build "$@"
        fi

        # Relative overlay paths keep the generated JSON independent of the
        # workspace path. Each invocation owns its own temporary files.
        mkdir -p build/formats
        overlay_dir=$(mktemp -d build/formats/.imports.XXXXXX)
        trap 'rm -rf "$overlay_dir"' EXIT
        trap 'exit 1' HUP INT TERM
        {
            printf 'package all\n\nimport (\n'
            printf '%s\n' "$selection" | tr ',' '\n' | while IFS= read -r name; do
                printf '\t_ "github.com/rabenauge/picsetgo/formats/%s"\n' "$name"
            done
            printf ')\n'
        } > "$overlay_dir/all.go"
        metadata_adapters > "$overlay_dir/adapters.go"
        {
            printf '{"Replace":{"formats/all/all.go":"%s/all.go"' "$overlay_dir"
            printf ',"metadata/all/adapters.go":"%s/adapters.go"' "$overlay_dir"
            # MPO uses the JPEG codec without registering standalone JPEG.
            case ",$selection," in
                *,jpeg,*) ;;
                *,mpo,*) printf ',"formats/jpeg/register.go":""' ;;
            esac
            case ",$selection," in
                *,mpo,*) ;;
                *) printf ',"metadata/all/mpo.go":""' ;;
            esac
            # DCX uses the PCX decoder without registering standalone PCX.
            case ",$selection," in
                *,pcx,*) ;;
                *,dcx,*) printf ',"formats/pcx/register.go":""' ;;
            esac
            # TIFF detection still needs the RAW probe, even in a build
            # that excludes the camera decoder and read-only RAW adapter.
            case ",$selection," in
                *,cameraraw,*) ;;
                *,tiff,*) printf ',"formats/cameraraw/register.go":""' ;;
                *) printf ',"metadata/all/raw.go":""' ;;
            esac
            case ",$selection," in
                *,basis,*) ;;
                *) printf ',"cmd/picsetgo/basis.go":""' ;;
            esac
            case ",$selection," in
                *,blp,*) ;;
                *) printf ',"cmd/picsetgo/blp.go":""' ;;
            esac
            case ",$selection," in
                *,fits,*) ;;
                *) printf ',"cmd/picsetgo/fits.go":"","cmd/picsetgo-wasm/fits.go":""' ;;
            esac
            case ",$selection," in
                *,dds,*) ;;
                *) printf ',"cmd/picsetgo/dds.go":"","cmd/picsetgo-wasm/dds.go":""' ;;
            esac
            case ",$selection," in
                *,ktx2,*) ;;
                *) printf ',"cmd/picsetgo/ktx2.go":"","cmd/picsetgo-wasm/ktx2.go":""' ;;
            esac
            case ",$selection," in
                *,tim,*) ;;
                *) printf ',"cmd/picsetgo/tim.go":"","cmd/picsetgo-wasm/tim.go":""' ;;
            esac
            case ",$selection," in
                *,gtx,*) ;;
                *) printf ',"cmd/picsetgo/gtx.go":""' ;;
            esac
            case ",$selection," in
                *,xtx,*) ;;
                *) printf ',"cmd/picsetgo/xtx.go":""' ;;
            esac
            case ",$selection," in
                *,txtr,*) ;;
                *) printf ',"cmd/picsetgo/txtr.go":""' ;;
            esac
            case ",$selection," in
                *,gxt,*) ;;
                *) printf ',"cmd/picsetgo/gxt.go":""' ;;
            esac
            case ",$selection," in
                *,ctpk,*) ;;
                *) printf ',"cmd/picsetgo/ctpk.go":""' ;;
            esac
            case ",$selection," in
                *,gnf,*) ;;
                *) printf ',"cmd/picsetgo/gnf.go":"","cmd/picsetgo-wasm/gnf.go":""' ;;
            esac
            case ",$selection," in
                *,tga,*) ;;
                *) printf ',"cmd/picsetgo/tga.go":"","cmd/picsetgo-wasm/tga.go":""' ;;
            esac
            case ",$selection," in
                *,bntx,*) ;;
                *) printf ',"cmd/picsetgo/bntx.go":"","cmd/picsetgo-wasm/bntx.go":""' ;;
            esac
            case ",$selection," in
                *,tpl,*) ;;
                *) printf ',"cmd/picsetgo/tpl.go":""' ;;
            esac
            case ",$selection," in
                *,webp,*) ;;
                *) printf ',"cmd/picsetgo/webp.go":"","cmd/picsetgo-wasm/webp.go":""' ;;
            esac
            printf '}}\n'
        } > "$overlay_dir/overlay.json"
        "$go_cmd" build -overlay "$overlay_dir/overlay.json" "$@"
        ;;
    *)
        printf 'Unknown build helper command "%s".\n' "$command" >&2
        exit 2
        ;;
esac
