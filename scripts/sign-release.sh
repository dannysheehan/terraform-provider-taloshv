#!/usr/bin/env bash
# Only run this step with a signing subkey. Never import a primary secret.
set +x
set -euo pipefail
umask 077
key=${GPG_SIGNING_KEY:?missing signing subkey}
passphrase=${GPG_PASSPHRASE:?missing passphrase}
unset GPG_SIGNING_KEY GPG_PASSPHRASE
primary=${GPG_PRIMARY_FINGERPRINT:?missing primary fingerprint}
signer=${GPG_SIGNING_FINGERPRINT:?missing signing fingerprint}
[[ $primary =~ ^[0-9A-F]{40}$ && $signer =~ ^[0-9A-F]{40}$ && $primary != "$signer" ]]
version=${1:?expected prerelease version}
dir=${2:?expected artifact directory}
bash scripts/check-release.sh "$version" "$dir"
sums="$dir/terraform-provider-taloshv_${version}_SHA256SUMS"
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
cleanup() {
  gpgconf --homedir "$GNUPGHOME" --kill gpg-agent || true
  rm -rf -- "$GNUPGHOME"
}
trap cleanup EXIT
mkdir -m 700 "$GNUPGHOME/verify"
printf '%s\n' "$key" | gpg --batch --quiet --import
unset key
# GnuPG colon field 15 distinguishes the primary stub (#) from a local secret (+).
gpg --batch --with-colons --list-secret-keys | awk -F: -v p="$primary" -v s="$signer" '
  $1=="sec" || $1=="ssb" {
    n++
    if (n==1 && $1=="sec" && $15=="#" && $4==1) primary=1
    if (n==2 && $1=="ssb" && $15=="+" && $4==1 && $12 ~ /s/) signer=1
  }
  $1=="fpr" { if (++f==1 && $10==p) a=1; if (f==2 && $10==s) b=1 }
  END { exit !(n==2 && f==2 && primary && signer && a && b) }'
printf '%s\n' "$passphrase" | gpg --batch --pinentry-mode loopback --passphrase-fd 0 \
  --local-user "${signer}!" --digest-algo SHA256 --detach-sign --output "$GNUPGHOME/release.sig" "$sums"
unset passphrase
gpg --batch --export "$primary" | gpg --homedir "$GNUPGHOME/verify" --batch --no-autostart --quiet --import
gpg --homedir "$GNUPGHOME/verify" --batch --no-autostart --status-fd 1 \
  --verify "$GNUPGHOME/release.sig" "$sums" |
  awk -v s="$signer" -v p="$primary" '$2=="VALIDSIG" && $3==s && $NF==p {valid=1} END {exit !valid}'
cp "$GNUPGHOME/release.sig" "$sums.sig"
