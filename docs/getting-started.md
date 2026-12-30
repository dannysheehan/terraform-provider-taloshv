# Run a first inventory and create a guest

Use this guide with a trusted checkout of the examples, an existing
Talos 1.15 host and a fresh Zsh session. Start with Terraform 1.16.2 or
OpenTofu 1.13.14. Choose one CLI per state directory. Keep state, plans and
client configuration out of Git. No public provider registry is required.

## Install the GitHub ZIP

Follow [release verification](releases.md#verify-a-download) for
`0.1.0-alpha.5` and the correct platform. Use `linux_amd64`,
`darwin_arm64` for Apple Silicon or `darwin_amd64` for Intel Macs.
Use the same version and platform below. Start in the repository root and
replace the verified ZIP path. The following commands use OpenTofu. Set
`cli=terraform` for Terraform.

```zsh
umask 077
repo=$PWD
cli=tofu
version=0.1.0-alpha.5
platform=linux_amd64
zip="$HOME/Downloads/terraform-provider-taloshv_${version}_${platform}.zip"
case "$cli" in
  tofu) registry=registry.opentofu.org ;;
  terraform) registry=registry.terraform.io ;;
esac
work=$(mktemp -d "$HOME/taloshv.XXXXXXXX")
mirror="$work/mirror/$registry/dannysheehan/taloshv"
mkdir -p "$mirror" "$work/inventory" "$work/guest"
cp "$zip" "$mirror/"
export TF_CLI_CONFIG_FILE="$work/local.tfrc"
cat > "$TF_CLI_CONFIG_FILE" <<EOF
provider_installation {
  filesystem_mirror {
    path = "$work/mirror"
  }
}
EOF
for target in inventory guest; do
  example=host
  if [[ $target == guest ]]; then example=virtual-machine; fi
  awk -v v="$version" '{print} /source =/ { print "      version = \"= " v "\"" }' \
    "$repo/examples/$example/main.tf" > "$work/$target/main.tf"
done
echo "Private working directory: $work"
```

The short provider address resolves under a different registry hostname
for each CLI. Pin the prerelease explicitly. A local mirror can report
an unauthenticated installation. Verify the signed checksums before use.
Preserve this private directory and back up its state while the guest exists.

## Inspect one host

Check your Talos context and endpoints first. Replace the example values
with the target node IP and short hostname. Provider access to the management
API is powerful. Use read-only credentials for inventory where possible.

```zsh
export TALOSCONFIG="$HOME/.talos/config"
export TF_VAR_node=192.0.2.10 TF_VAR_expected_hostname=worker-1
cd "$work/inventory"
"$cli" init -backend=false
"$cli" validate
"$cli" plan
```

Confirm the hostname and check the listed guest names, storage pools and
content libraries. Inventory does not upload an image. Inspect the selected
library separately and verify the cloud image digest and virtual size.

## Create a disposable guest

Read [the writer and recovery rules](../SECURITY.md) first. Use the
[VM guide](resources/virtual_machine.md#first-run) for the remaining
`TF_VAR_*` inputs and the three `TALOSHV_MAX_*` budgets. Check the node's
existing commitments. The example defaults to 8 GiB. On this branch set
`TF_VAR_disk_size_gib=10` for an image with a 10 GiB virtual disk. Size the
guest from the virtual disk, even if the download is smaller.

```zsh
cd "$work/guest"
"$cli" init -backend=false
"$cli" validate
"$cli" plan -out=create.tfplan
```

Proceed only after reviewing a single expected creation. Coordinate all host
configuration writers. Use credentials with permission to manage this host.

```zsh
TALOSHV_EXCLUSIVE_WRITER=1 "$cli" apply create.tfplan
"$cli" plan -detailed-exitcode
```

A repeat plan should exit zero. Check the guest's console and cloud-init
status. When the guest agent reports a single usable IPv4 address, use
`"$cli" output -raw vm_ip`. Verify the SSH host key independently.

## Retire the test guest

```zsh
"$cli" plan -destroy -out=retire.tfplan
```

Confirm that only your test guest will be removed. Then run
`TALOSHV_EXCLUSIVE_WRITER=1 "$cli" apply retire.tfplan`. All guest disks
remain in the pool. Inspect them separately before reusing a name.
For a failed apply, follow [interruption recovery](recovery.md).
