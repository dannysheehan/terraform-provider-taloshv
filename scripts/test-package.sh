#!/usr/bin/env bash
set -euo pipefail

version=${1:?expected version}
platform=${2:?expected Terraform platform}
cli=${3:-terraform}
case "$cli" in
  terraform) registry=registry.terraform.io ;;
  tofu) registry=registry.opentofu.org ;;
  *) echo "Expected terraform or tofu" >&2; exit 1 ;;
esac
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) native=linux_amd64 ;;
  Darwin-arm64) native=darwin_arm64 ;;
  Darwin-x86_64) native=darwin_amd64 ;;
  *) echo "Unsupported test runner" >&2; exit 1 ;;
esac
[[ $platform == "$native" ]] || { echo "Expected $platform, found $native" >&2; exit 1; }
export CHECKPOINT_DISABLE=1
"$cli" version -json | jq -e --arg platform "$platform" '.platform == $platform'

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
prefix=terraform-provider-taloshv_${version}
archive=${prefix}_${platform}.zip
(
  cd dist/packages
  awk -v file="$archive" '$2 == file {print}' "${prefix}_SHA256SUMS" | shasum -a 256 -c -
)
mirror="$work/mirror/$registry/dannysheehan/taloshv"
mkdir -p "$mirror"
cp "dist/packages/$archive" "$mirror/"
export TF_CLI_CONFIG_FILE="$work/terraform.rc"
printf 'provider_installation {\n filesystem_mirror {\n path = "%s/mirror"\n }\n}\n' "$work" > "$TF_CLI_CONFIG_FILE"
for example in host virtual-machine registry; do
  mkdir "$work/$example"
  # Use the candidate version even when the published examples pin an older release.
  source_file="examples/$example/main.tf"
  if [[ $example == registry ]]; then
    source_file=docs/index.md
  fi
  awk -v version="$version" -v example="$example" '
    example=="registry" && /^```hcl$/ { code=1; next }
    example=="registry" && code && /^```$/ { exit }
    example=="registry" && !code { next }
    $1=="version" { print "      version = \"= " version "\""; pins++; next }
    { print }
    END { if (pins != 1) exit 1 }
  ' "$source_file" > "$work/$example/main.tf"
  if [[ $example == registry ]]; then
    grep -q 'data "taloshv_host"' "$work/$example/main.tf"
  fi
  "$cli" -chdir="$work/$example" init -backend=false -input=false
  "$cli" -chdir="$work/$example" validate
  "$cli" -chdir="$work/$example" providers schema -json |
    jq -e --arg source "$registry/dannysheehan/taloshv" '.provider_schemas[$source] |
      (.resource_schemas | has("taloshv_virtual_machine")) and
      (.data_source_schemas | has("taloshv_host"))'
done
