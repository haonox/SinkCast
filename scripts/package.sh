#!/usr/bin/env bash
# Create the Linux amd64 release from the project root. Never copy the working tree.
set -euo pipefail
[[ $(go env GOOS)/$(go env GOARCH) == linux/amd64 && $(go env CGO_ENABLED) == 1 ]] ||
    { echo "Linux amd64 with CGO enabled is required" >&2; exit 1; }
command -v patchelf >/dev/null || { echo "Install patchelf to package SinkCast" >&2; exit 1; }

mkdir -p dist
tmp=$(mktemp -d dist/.package.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$tmp/sinkcast" ./cmd/sinkcast
name="sinkcast-v$("$tmp/sinkcast" version | awk '{print $NF}')-linux-amd64"
root="$tmp/$name"
mkdir -p "$root"/{bin,lib,licenses,scripts,doc}
mv "$tmp/sinkcast" "$root/bin/"
cp README.md LICENSE NOTICE "$root/"
cp doc/technical-report.md doc/preview.svg doc/license.svg "$root/doc/"
cp scripts/download-model.sh "$root/scripts/"

# The default cgo RUNPATH points into the builder's Go module cache.
sherpa=$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-linux/v2)
cp "$sherpa"/lib/x86_64-unknown-linux-gnu/{libsherpa-onnx-c-api,libonnxruntime}.so "$root/lib/"
patchelf --set-rpath '$ORIGIN/../lib' "$root/bin/sinkcast"
"$root/bin/sinkcast" version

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

# ONNX Runtime shipped with sherpa-onnx-go-linux v2.0.4.
for file in LICENSE ThirdPartyNotices.txt; do
    curl -fsSL --retry 3 "https://raw.githubusercontent.com/microsoft/onnxruntime/v1.28.2/$file" \
        -o "$root/licenses/onnxruntime-$file"
done
(cd "$root/licenses" && sha256sum --check <<'CHECKSUMS'
2f07c72751aed99790b8a4869cf2311df85a860b22ded05fa22803587a48922c  onnxruntime-LICENSE
0e07b95f3a8d6230037707c5c4a2b554d12c4cb67369669ac255635528ffcee2  onnxruntime-ThirdPartyNotices.txt
CHECKSUMS
)
tar --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 -C "$tmp" -czf "dist/$name.tar.gz" "$name"
(cd dist && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
echo "Created dist/$name.tar.gz"
