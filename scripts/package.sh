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
go mod verify
go test -ldflags "$flags" ./...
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
  sha256sum -c "${prefix}_SHA256SUMS"
)

mirror="$work/mirror/registry.terraform.io/dannysheehan/taloshv"
mkdir -p "$mirror"
cp "dist/packages/${prefix}_linux_amd64.zip" "$mirror/"
export TF_CLI_CONFIG_FILE="$work/terraform.rc" CHECKPOINT_DISABLE=1
printf 'provider_installation {\n filesystem_mirror {\n path = "%s/mirror"\n }\n}\n' "$work" > "$TF_CLI_CONFIG_FILE"
for example in host virtual-machine; do
  mkdir "$work/$example"
  sed "/source =/a\\      version = \"= $RELEASE_VERSION\"" "examples/$example/main.tf" > "$work/$example/main.tf"
  terraform -chdir="$work/$example" init -backend=false -input=false
  terraform -chdir="$work/$example" validate
done
