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
        {
            printf '{"Replace":{"formats/all/all.go":"%s/all.go"' "$overlay_dir"
            case ",$selection," in
                *,basis,*) ;;
                *) printf ',"cmd/picsetgo/basis.go":""' ;;
            esac
            case ",$selection," in
                *,blp,*) ;;
                *) printf ',"cmd/picsetgo/blp.go":""' ;;
            esac
            case ",$selection," in
                *,dds,*) ;;
                *) printf ',"cmd/picsetgo/dds.go":""' ;;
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
