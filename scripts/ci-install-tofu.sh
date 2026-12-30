#!/usr/bin/env bash
# Install only into a temporary directory on a native package-test runner.
set -euo pipefail
version=1.13.14
case "${1:?expected platform}" in
  linux_amd64) digest=0d0db2d476be176904cb4f3052560ee9ca2c85cf6c8d707186988ffd4ef18bea ;;
  darwin_amd64) digest=4946a30438c9c2eddbf5beb29ed7285c57db7082ac496c1afc6d8096b82bde9d ;;
  darwin_arm64) digest=26756ddc4f18946ec25ded7173d7c56eb338312dee5797f3f23390d559178cd3 ;;
  *) exit 1 ;;
esac
dir=$(mktemp -d "${RUNNER_TEMP:?}/opentofu.XXXXXX")
cd "$dir"
curl -fsSL --retry 3 "https://github.com/opentofu/opentofu/releases/download/v$version/tofu_${version}_$1.zip" -o tofu.zip
echo "$digest  tofu.zip" | shasum -a 256 -c -
unzip -q tofu.zip tofu
echo "$dir" >> "${GITHUB_PATH:?}"
