#!/usr/bin/env bash
set -euo pipefail

# Run from the repository root on Linux amd64.
export RELEASE_VERSION="${1:?provide a prerelease version without v}"
[[ $RELEASE_VERSION =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)-(alpha|beta|rc)\.[1-9][0-9]*$ ]] || {
  echo "Expected a prerelease such as 0.1.0-alpha.1" >&2
  exit 1
}
name=terraform-provider-taloshv
prefix=${name}_${RELEASE_VERSION}
flags="-X github.com/dannysheehan/terraform-provider-taloshv/internal/provider.version=$RELEASE_VERSION"
go mod tidy -diff
go mod verify
git diff --exit-code -- go.mod go.sum
go test -mod=readonly -ldflags "$flags" ./...
goreleaser check
goreleaser release --snapshot --clean --parallelism 3

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(
  cd dist/packages
  for os in linux darwin windows; do
    for arch in amd64 arm64; do
      zip="${prefix}_${os}_${arch}.zip"
      exe="${name}_v${RELEASE_VERSION}"
      if [[ $os == windows ]]; then exe+=.exe; fi
      diff -u <(printf '%s\n' LICENSE "$exe" | sort) <(unzip -Z1 "$zip" | sort)
      sha256sum "$zip"
    done
  done > "$work/expected"
  diff -u <(sort "$work/expected") <(sort "${prefix}_SHA256SUMS")
  cp ../../terraform-registry-manifest.json "${prefix}_manifest.json"
  sha256sum "${prefix}_manifest.json" "${prefix}"_{darwin,linux,windows}_{amd64,arm64}.zip > "${prefix}_SHA256SUMS"
  mkdir "$work/release"
  cp "${prefix}_"*.zip "${prefix}_manifest.json" "${prefix}_SHA256SUMS" "$work/release/"
)

bash scripts/check-release.sh "$RELEASE_VERSION" "$work/release"
bash scripts/test-package.sh "$RELEASE_VERSION" linux_amd64
