#!/bin/sh
set -eu

name=sherpa-onnx-x-asr-160ms-streaming-zipformer-transducer-zh-en-punct-int8-2026-06-05
sha=8a6fca056e1a342546edd78be4d50274e2c01898e7b8ae8fc336f6410319c399
models=${SINKCAST_MODELS_DIR:-models}
dir=$models/$name
if [ "${1:-}" = --path ]; then
    realpath -m "$dir"
    exit 0
fi
if [ "$#" -ne 0 ]; then echo "Usage: $0 [--path]" >&2; exit 2; fi

check_model() {
    root=$1
    for file in encoder.int8.onnx decoder.onnx joiner.int8.onnx tokens.txt; do
        if [ ! -s "$root/$file" ]; then
            echo "Incomplete model: missing $root/$file" >&2
            exit 1
        fi
    done
}

if [ -e "$dir" ]; then
    check_model "$dir"
    echo "Using existing model at $dir"
    exit 0
fi

mkdir -p "$models"
tmp=$(mktemp -d "$models/.download.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
archive=$models/$name.tar.bz2
if [ ! -f "$archive" ]; then
    archive=$tmp/model.tar.bz2
    curl -fL --retry 3 --connect-timeout 30 -o "$archive" \
        "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/$name.tar.bz2"
fi
printf '%s  %s\n' "$sha" "$archive" | sha256sum -c -
tar --no-same-owner -xjf "$archive" -C "$tmp"
check_model "$tmp/$name"
mv -T "$tmp/$name" "$dir"
echo "Installed $dir"
