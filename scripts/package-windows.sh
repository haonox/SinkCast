#!/usr/bin/env bash
# Cross-compile on Ubuntu. Only allowlisted model files enter the portable ZIP.
set -euo pipefail
export GOOS=windows GOARCH=amd64 CGO_ENABLED=1
export CC=${WINDOWS_CC:-x86_64-w64-mingw32-gcc}
for tool in "$CC" zip; do
    command -v "$tool" >/dev/null || { echo "Missing $tool" >&2; exit 1; }
done
version=$(<internal/cli/version.txt)
name=sinkcast-v$version-windows-amd64
mkdir -p dist
tmp=$(mktemp -d dist/.windows.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
root=$tmp/$name
mkdir -p "$root"/{licenses,workspace}
go build -trimpath -buildvcs=false -ldflags='-s -w' \
    -o "$root/sinkcast.exe" ./cmd/sinkcast
sherpa=$(go list -m -f '{{.Dir}}' github.com/k2-fsa/sherpa-onnx-go-windows/v2)
cp "$sherpa"/lib/x86_64-pc-windows-gnu/{sherpa-onnx-c-api,onnxruntime}.dll "$root/"
cp LICENSE "$root/"
bash scripts/licenses.sh "$root"
curl -fsSL --retry 3 https://raw.githubusercontent.com/Gilgamesh-J/X-ASR/main/LICENSE -o "$root/licenses/X-ASR.txt"
echo "c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4  $root/licenses/X-ASR.txt" | sha256sum -c -
sed '/^The separately downloaded X-ASR/d' NOTICE >"$root/NOTICE"
echo 'X-ASR (https://github.com/Gilgamesh-J/X-ASR) is included under licenses/X-ASR.txt.' >>"$root/NOTICE"

./scripts/download-model.sh
src=$(./scripts/download-model.sh --path)
dest="$root/models/${src##*/}"
mkdir -p "$dest"
cp "$src"/{encoder.int8.onnx,decoder.onnx,joiner.int8.onnx,tokens.txt} "$dest/"
(cd "$dest" && sha256sum --check <<'CHECKSUMS'
68633dced8b8891be5b9309496cd939bbeba9188f1c1774957196f11a491aa25  encoder.int8.onnx
a1cbc9eac2d5e3fb6617a218c67ad6daaa7f4e0fd225f08b2c22ab0413c8c257  decoder.onnx
aedb7fa697b2ab43f20499826fff7c997eea7d67db77be97769aeeeb726e63b3  joiner.int8.onnx
b818a60878b9aae978cbb8ad594acbd403d76d1af2e31ef4197c84e2dbdba27c  tokens.txt
CHECKSUMS
)

# Never include the developer's .env or interview materials.
printf 'DEEPSEEK_API_KEY=\r\n' >"$root/.env"
touch "$root"/workspace/{resume,job}.md
for script in start.bat start-background.bat stop.bat; do
    sed 's/$/\r/' "scripts/windows/$script" >"$root/$script"
done
sed 's/$/\r/' doc/windows.md >"$root/README.txt"
(cd "$tmp" && zip -q -r -X "$name.zip" "$name")
mv "$tmp/$name.zip" dist/
(cd dist && sha256sum "$name.zip" >"$name.zip.sha256")
echo "Created dist/$name.zip"
