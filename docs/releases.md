# GitHub prereleases

Install beta.2 with Terraform from the
[Terraform Registry](https://registry.terraform.io/providers/dannysheehan/taloshv/latest).
The [installation guide](getting-started.md) also covers OpenTofu using
[GitHub Releases](https://github.com/dannysheehan/terraform-provider-taloshv/releases).
Review [the safety model](../SECURITY.md) before granting access to Talos.

## Verify a download

Use Cosign 3, GitHub CLI and GNU coreutils. Choose the exact prerelease and
platform you want. Check the release's source commit against the reviewed
commit on main. Run in a fresh directory. The example uses Linux amd64.

```zsh
(
  set -eu
  repo=dannysheehan/terraform-provider-taloshv
  version=0.1.0-beta.2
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
GOMAXPROCS=3 bash scripts/package.sh 0.1.0-beta.2
```

This replaces only the generated `dist/packages/` directory. GoReleaser
uses snapshot mode for packaging without a tag or publication. The script
tests the versioned provider, checks the manifest and six ZIP hashes, and
installs the Linux amd64 ZIP into a temporary Terraform filesystem mirror to
validate both examples and the Registry overview, then inspect the resource and data source schemas.

GitHub Actions checks both Terraform and checksum-pinned OpenTofu 1.13.14
on Linux amd64 and macOS 26 Intel and Apple Silicon
using the matching ZIPs from the package job. Each runner checks the archive
checksum, host architecture and CLI platform. Both jobs must pass
before publication. These tests do not connect to Talos or exercise live
VM operations. A separate Windows job runs mount tests. Linux arm64 and
both Windows packages still need native CLI installation tests.

## Registry packaging and signing

Beta.2 is the first release on the Terraform Registry. Alpha.1 through
alpha.6 and beta.1 remain available on GitHub with Sigstore signatures only.
The Registry reports a missing SHASUMS signature for those seven versions
because they lack a detached GPG signature. Resyncing cannot supply that
file. Preserve the original releases and use beta.2 for Registry installs.

The [Registry requirements](https://developer.hashicorp.com/terraform/registry/providers/publishing)
call for a versioned manifest and a detached binary GPG signature. The
Plugin Framework provider serves protocol 6. The package job copies
`terraform-registry-manifest.json` to the versioned `_manifest.json` asset.
The checksum list covers that file and all six ZIPs. GPG and Sigstore
authenticate the same list. The expected release has ten assets, including
`_SHA256SUMS`, `_SHA256SUMS.sig` and `_SHA256SUMS.sigstore.json`.

### Protected environment

In GitHub Settings → Environments, use `release` with the single selected
branch `main`, a required maintainer review and administrator bypass disabled.
The solo maintainer may approve their own dispatch. Review the commit, any
workflow or signing changes and all check results before approval. Any job
that can enter this environment could read its secrets. Reject unexpected
deployment requests. Keep these values out of repository-wide secrets.

| Environment setting | Purpose |
| --- | --- |
| Secret `GPG_SIGNING_KEY` | Armored export containing only the protected RSA signing subkey and a primary stub |
| Secret `GPG_PASSPHRASE` | Dedicated passphrase for that CI copy |
| Variable `GPG_PRIMARY_FINGERPRINT` | Full uppercase primary fingerprint, no spaces |
| Variable `GPG_SIGNING_FINGERPRINT` | Full uppercase signing subkey fingerprint, no spaces |

Verify the public fingerprints against independent records. Never upload a
full secret key backup or its passphrase. Use a separate GPG home when
reprotecting a CI copy. Check for one unavailable primary (`sec#`) and one
available signing subkey (`ssb`). Follow the
[GnuPG export documentation](https://www.gnupg.org/documentation/manuals/gnupg/Operational-GPG-Commands.html)
and test a restore before relying on the backup. Keep the primary available
separately for renewal. Rotate the environment secrets and update the
registered public key when replacing a signing subkey.

### Rehearse without publishing

On Linux amd64 use the build tools above plus GnuPG, OpenSSL and OpenTofu
1.13.14. Use a clean disposable checkout. No personal key, environment
secrets, GitHub write token or cluster access is needed.

```zsh
version=0.1.0-beta.2
GOMAXPROCS=3 bash scripts/package.sh "$version" &&
  bash scripts/test-package.sh "$version" linux_amd64 tofu &&
  bash scripts/test-release.sh "$version"
```

The last command makes a disposable key, rejects a full private key,
wrong signer and tampered metadata, and verifies a detached signature.
The temporary signature is discarded. Pull requests and manual dispatches
with the publish checkbox cleared run this rehearsal and test native macOS packages.
They never request the release environment or create a tag.

## Maintainer procedure

1. Merge the reviewed change and verify the intended main commit. Wait for
   provider, Windows mount, security and both CodeQL analysis checks to pass.
2. Under Actions → Prerelease → Run workflow, choose **main**, enter a fresh
   version without the leading v and enable the publish checkbox only when ready.
   Supported suffixes are `alpha.N`, `beta.N` and `rc.N` with positive N.
3. Inspect the run and approve the pending `release` deployment. The job checks
   main, tag availability and build contents again. It verifies the subkey
   signature with a separate public keyring, adds a public GitHub OIDC
   Sigstore signature and creates a GitHub prerelease. A failure requires
   inspection of the workflow, tag and draft releases before retrying.
4. Download all ten assets into a clean directory. For new releases, follow
   the Cosign check above using the intended version and reviewed commit.
   Also verify the GPG signature with a keyring containing the independently
   authenticated publisher key and check all seven hashes. For example, in
   the download directory with `version` set to the published version:

```zsh
sums="terraform-provider-taloshv_${version}_SHA256SUMS"
gpg --verify "$sums.sig" "$sums" && sha256sum -c "$sums"
```

5. Check the [provider versions](https://registry.terraform.io/providers/dannysheehan/taloshv/latest)
   after publishing. The provider is already registered. If a new version
   is missing, inspect its ingestion status and follow
   [HashiCorp’s resync guidance](https://developer.hashicorp.com/terraform/registry/faq).
6. In a new directory with no mirror, overrides or lock file, use the
   [provider example](index.md) pinned to the registered version. Run
   `terraform init -backend=false` and `terraform validate`. Confirm the
   expected signer and provider source. No apply is required. A successful
   local signature test alone cannot confirm Registry acceptance.
7. After verification, update the examples in [Getting started](getting-started.md)
   and this guide together. Keep OpenTofu mirror instructions until that
   registry is independently verified.

Registry registration and a stable release are separate decisions.
