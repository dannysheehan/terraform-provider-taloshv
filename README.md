# Terraform provider for Talos Hypervisor

[![Provider checks](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml/badge.svg)](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml)

Manage native Talos Hypervisor guests and inspect storage pools and content libraries
through Terraform or OpenTofu. This independent community project is unaffiliated with
Sidero Labs and HashiCorp.

**[Beta 1](https://github.com/dannysheehan/terraform-provider-taloshv/releases/tag/v0.1.0-beta.1).**
Terraform and OpenTofu package tests cover Linux amd64 and macOS on Intel
and Apple Silicon. Windows and Linux arm64 packages remain experimental
pending native CLI tests.

Start with the read-only [host data source](docs/data-sources/host.md).
The [virtual machine resource](docs/resources/virtual_machine.md) creates,
imports, gracefully stops, starts and retires UEFI guests. Retirement
keeps all disks. Version 0.1.0-alpha.2 adds [guest initialization](docs/resources/virtual_machine.md#guest-login-and-ipv4-discovery)
and IPv4 discovery. Version 0.1.0-alpha.3 adds [extra disks and NICs](docs/resources/virtual_machine.md#additional-disks-and-interfaces)
and offline CPU and memory resizing. There is no Registry release.

[Get started with a verified GitHub ZIP](docs/getting-started.md) using
Terraform 1.16.2 or OpenTofu 1.13.14. Use separate state directories.
See [interruption recovery](docs/recovery.md) if an apply loses contact
with the host.

**Before using the VM resource**, coordinate exclusive access to the host
configuration. Talos 1.15 applies whole machine configurations and lacks
an atomic revision guard. Review the [safety model](SECURITY.md) and
[roadmap](docs/roadmap.md). When [planning multiple guests](docs/resources/virtual_machine.md#planning-more-than-one-guest),
check their combined requirements. Each resource checks capacity independently.

```hcl
data "taloshv_host" "worker" {
  node              = "192.0.2.10"
  expected_hostname = "worker-1"
}

output "guests" {
  value = data.taloshv_host.worker.virtual_machines
}
```

## Try read-only inventory

Use Go 1.27.5 and Terraform CLI. The first inventory run was tested on
Linux amd64 with Terraform 1.16.2 and Talos 1.15.0. Use a trusted, existing
Talos client configuration with access to the target node. Check its active
context and endpoints first. Inventory reads use the native Talos Go client.

From the repository root, run the following in a fresh shell. Replace the
sample node, short hostname and configuration path with your own values.

```zsh
umask 077
work=$(mktemp -d)
mkdir "$work/bin"
go build -mod=readonly -o "$work/bin/terraform-provider-taloshv" .
cp examples/host/main.tf "$work/"
cd "$work"
cat > local.tfrc <<EOF
provider_installation {
  dev_overrides {
    "dannysheehan/taloshv" = "$work/bin"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE="$work/local.tfrc"
export TALOSCONFIG="$HOME/.talos/config"
export TF_VAR_node=192.0.2.10
export TF_VAR_expected_hostname=worker-1
terraform validate
terraform plan -input=false
```

The development override loads the local executable directly. Skip
`terraform init` in this example. Close the shell when finished so the
override stays isolated. Keep inventory output and state private.

See [contributing](CONTRIBUTING.md), [security](SECURITY.md) and the
[Apache 2.0 license](LICENSE).
