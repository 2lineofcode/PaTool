#!/bin/sh
set -eu

model=.appdata/hy-mt2/Hy-MT2-7B-Q4_K_M.gguf
sha256=9f96256500f3fc1ab4d64336b58f52a949a95ad7516b0c229476eef782f9f77b
if printf '%s  %s\n' "$sha256" "$model" | sha256sum --check --status; then
    exit 0
fi

tmp=$(mktemp "$model.XXXXXX")
trap 'rm -f "$tmp"' EXIT
curl --fail --location --retry 3 --output "$tmp" \
    https://huggingface.co/tencent/Hy-MT2-7B-GGUF/resolve/0924f827befbb4f3db4cea8a07dc74fa94024662/Hy-MT2-7B-Q4_K_M.gguf
printf '%s  %s\n' "$sha256" "$tmp" | sha256sum --check
chmod 644 "$tmp"
mv -f "$tmp" "$model"
