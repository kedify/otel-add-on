#!/usr/bin/env bash
set -euo pipefail

bin="${1:?expected a hardened binary}"
module="${2:?expected the Go FIPS module version}"
arch="${3:?expected the target architecture}"

# Go records the resolved snapshot, e.g. v1.0.0-c2097c7c.
alias_file="$(go env GOROOT)/lib/fips140/$module.txt"
if [[ -f "$alias_file" ]]; then
  module=$(<"$alias_file")
fi
info=$(go version -m "$bin")
for setting in "GOFIPS140=$module" CGO_ENABLED=0 GOOS=linux "GOARCH=$arch"; do
  if ! grep -Fxq $'\tbuild\t'"$setting" <<<"$info"; then
    echo "$bin is missing $setting" >&2
    exit 1
  fi
done

mkdir -p dist/fips-buildinfo
printf '%s\n' "$info" > "dist/fips-buildinfo/otel-add-on-hardened-$arch.txt"
