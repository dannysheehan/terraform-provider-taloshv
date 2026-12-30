#!/usr/bin/env bash
# Exercise the exact signing path with a disposable identity. No production secrets.
set -euo pipefail
umask 077
version=${1:?expected prerelease version}
export GNUPGHOME
GNUPGHOME=$(mktemp -d)
cleanup() {
  gpgconf --homedir "$GNUPGHOME" --kill gpg-agent || true
  rm -rf -- "$GNUPGHOME"
}
trap cleanup EXIT
dir=$GNUPGHOME/packages
mkdir "$dir"
prefix=terraform-provider-taloshv_${version}
cp dist/packages/"${prefix}_"*.zip dist/packages/"${prefix}_manifest.json" dist/packages/"${prefix}_SHA256SUMS" "$dir/"
bash scripts/check-release.sh "$version" "$dir"
password=$(openssl rand -hex 24)
test_gpg() {
  printf '%s\n' "$password" | gpg --batch --pinentry-mode loopback --passphrase-fd 0 "$@"
}
test_gpg --quick-generate-key 'Local signing test <test@example.invalid>' rsa2048 cert 1d
primary=$(gpg --with-colons --list-secret-keys | awk -F: '$1=="fpr" {print $10}')
test_gpg --quick-add-key "$primary" rsa2048 sign 1d
signer=$(gpg --with-colons --list-secret-keys | awk -F: '$1=="fpr" && ++n==2 {print $10}')
subkey=$(test_gpg --armor --export-secret-subkeys "${signer}!")
sign() {
  GPG_PRIMARY_FINGERPRINT=$primary GPG_SIGNING_FINGERPRINT=$1 GPG_SIGNING_KEY=$2 \
    GPG_PASSPHRASE=$password bash scripts/sign-release.sh "$version" "$dir"
}
reject() {
  if "$@" >/dev/null 2>&1; then
    echo "Unexpected acceptance of invalid signing input" >&2
    exit 1
  fi
  [[ ! -e $dir/${prefix}_SHA256SUMS.sig ]]
}
reject sign "$signer" "$(test_gpg --armor --export-secret-keys "$primary")"
reject sign "0000000000000000000000000000000000000000" "$subkey"
printf '\n' >> "$dir/${prefix}_manifest.json"
reject bash scripts/check-release.sh "$version" "$dir"
cp terraform-registry-manifest.json "$dir/${prefix}_manifest.json"
printf 'extra\n' >> "$dir/${prefix}_SHA256SUMS"
reject bash scripts/check-release.sh "$version" "$dir"
cp "dist/packages/${prefix}_SHA256SUMS" "$dir/"
sign "$signer" "$subkey"
gpg --batch --verify "$dir/${prefix}_SHA256SUMS.sig" "$dir/${prefix}_SHA256SUMS"
printf '\n' >> "$dir/${prefix}_SHA256SUMS"
if gpg --batch --verify "$dir/${prefix}_SHA256SUMS.sig" "$dir/${prefix}_SHA256SUMS" 2>/dev/null; then
  echo "Signature accepted a modified checksum list" >&2
  exit 1
fi
echo "Disposable signing and rejection tests passed"
