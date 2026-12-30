#!/usr/bin/env bash
# Run before signing on a fresh Linux runner. Trust only fixed artifact names.
set -euo pipefail
export LC_ALL=C
version=${1:?expected prerelease version}
dir=${2:?expected artifact directory}
[[ $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-(alpha|beta|rc)\.[1-9][0-9]*$ ]]
prefix=terraform-provider-taloshv_${version}
manifest=${prefix}_manifest.json
sums=${prefix}_SHA256SUMS
jq -e -s '. == [{"version":1,"metadata":{"protocol_versions":["6.0"]}}]' terraform-registry-manifest.json >/dev/null
cmp terraform-registry-manifest.json "$dir/$manifest"
cd "$dir"
files=("$manifest" "${prefix}"_{darwin,linux,windows}_{amd64,arm64}.zip)
for file in "${files[@]}" "$sums"; do
  [[ -f $file && -s $file && ! -L $file ]]
done
diff -u <(printf '%s\n' "${files[@]}" "$sums" | sort) <(find . -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
# Compare exact bytes including newlines. Never follow paths supplied in a manifest.
sha256sum "${files[@]}" | cmp - "$sums"
