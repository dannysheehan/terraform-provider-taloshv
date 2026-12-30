# GitHub prereleases

These experimental packages are distributed through [GitHub Releases](https://github.com/dannysheehan/terraform-provider-taloshv/releases).
The Terraform Registry is a separate publication step. Review [the safety model](../SECURITY.md)
before granting the provider access to Talos.

## Verify a download

Use Cosign 3, GitHub CLI and GNU coreutils. Choose the exact prerelease and
platform you want. Check the release's source commit against the reviewed
commit on main. Run in a fresh directory. The example uses Linux amd64.

```zsh
(
  set -eu
  repo=dannysheehan/terraform-provider-taloshv
  version=0.1.0-alpha.5
  prefix=terraform-provider-taloshv_${version}
  archive=${prefix}_linux_amd64.zip
  sums=${prefix}_SHA256SUMS
  gh release download "v$version" -R "$repo" -p "$archive" -p "$sums" -p "$sums.sigstore.json"
  commit=$(gh api "repos/$repo/commits/v$version" --jq .sha)
  cosign verify-blob --bundle "$sums.sigstore.json" \
    --certificate-identity "https://github.com/$repo/.github/workflows/prerelease.yml@refs/heads/main" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    --certificate-github-workflow-sha "$commit" "$sums"
  awk -v file="$archive" '$2 == file { print }' "$sums" | sha256sum -c -
)
```

Stop if either verification fails. The bundle authenticates the workflow that
signed the checksum list. The selected checksum verifies the downloaded ZIP.
Terraform may describe a filesystem mirror installation as unauthenticated
because it does not check this Sigstore bundle.

## Local build

On Linux amd64 use Go 1.27.5, GoReleaser 2.20.7, Terraform 1.16.2, Bash,
unzip, jq, shasum and GNU coreutils. Start from a clean checkout without cluster credentials.

```zsh
GOMAXPROCS=3 bash scripts/package.sh 0.1.0-alpha.5
```

This replaces only the generated `dist/packages/` directory. GoReleaser
uses snapshot mode for packaging without a tag or publication. The script
tests the versioned provider, checks six ZIPs and their SHA-256 hashes, and
installs the Linux amd64 ZIP into a temporary Terraform filesystem mirror to
validate both examples and inspect the resource and data source schemas.

GitHub Actions checks both Terraform and checksum-pinned OpenTofu 1.13.14
on Linux amd64 and macOS 26 Intel and Apple Silicon
using the matching ZIPs from the package job. Each runner checks the archive
checksum, host architecture and CLI platform. Both jobs must pass
before publication. These tests do not connect to Talos or exercise live
VM operations. A separate Windows job runs mount tests. Linux arm64 and
both Windows packages still need native CLI installation tests.

## Maintainer procedure

1. Merge the reviewed change. Wait for provider, Windows mount, security and CodeQL jobs
   on main to succeed. Confirm the intended commit and review its changes.
2. Under Actions, choose **Prerelease**, select **Run workflow** on **main**
   and enter a new version without the leading v. Supported suffixes are
   `alpha.N`, `beta.N` and `rc.N` with a positive integer N.
3. The publish job checks main again, signs the checksums with GitHub OIDC
   and Cosign, verifies the signature and publishes a GitHub prerelease.
   The workflow identity and signing event are public. No personal key or
   Registry credentials are needed.
4. Verify a downloaded archive using the steps above. If publication fails,
   inspect the workflow, tag and any draft release before retrying. Never
   overwrite a published tag. Use a new version for corrections.
5. After verification, update the installation and verification examples in
   [Getting started](getting-started.md) and this guide together. Pin the
   same published version in the local packaging example.

Pull requests exercise packaging only. They cannot run the publish job.
The workflow does not upload to the Terraform Registry or create a stable release.
