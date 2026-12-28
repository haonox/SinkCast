#!/usr/bin/env bash
# Collect notices for only the modules linked into this target.
set -euo pipefail
root=$1
cp "$(go env GOROOT)/LICENSE" "$root/licenses/Go.txt"
go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Version}}{{end}}{{end}}' ./cmd/sinkcast |
    sort -u >"$root/licenses/modules.txt"
while read -r module version; do
    dir=$(go list -m -f '{{.Dir}}' "$module")
    for license in LICENSE LICENSE.txt LICENCE; do
        if [[ -f $dir/$license ]]; then
            cp "$dir/$license" "$root/licenses/${module//\//-}.txt"
            break
        fi
    done
    [[ -f "$root/licenses/${module//\//-}.txt" ]] || { echo "Missing license for $module $version" >&2; exit 1; }
done <"$root/licenses/modules.txt"

# ONNX Runtime shipped with sherpa-onnx-go v2.0.4.
for file in LICENSE ThirdPartyNotices.txt; do
    curl -fsSL --retry 3 "https://raw.githubusercontent.com/microsoft/onnxruntime/v1.28.2/$file" \
        -o "$root/licenses/onnxruntime-$file"
done
(cd "$root/licenses" && sha256sum --check <<'CHECKSUMS'
2f07c72751aed99790b8a4869cf2311df85a860b22ded05fa22803587a48922c  onnxruntime-LICENSE
0e07b95f3a8d6230037707c5c4a2b554d12c4cb67369669ac255635528ffcee2  onnxruntime-ThirdPartyNotices.txt
CHECKSUMS
)
