# Terraform provider for Talos Hypervisor

[![Provider checks](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml/badge.svg)](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml)

Inspect native Talos Hypervisor guests, storage pools and content libraries
through Terraform. This independent community project is unaffiliated with
Sidero Labs and HashiCorp.

**Experimental, read-only.** The provider has one [host data source](docs/data-sources/host.md).
It has no managed resources and no Registry release. VM lifecycle support
is [planned](docs/roadmap.md). OpenTofu compatibility is unverified.

```hcl
data "taloshv_host" "worker" {
  node              = "192.0.2.10"
  expected_hostname = "worker-1"
}

output "guests" {
  value = data.taloshv_host.worker.virtual_machines
}
```

## Try a local build

Use Go 1.27.5 and Terraform CLI. The first inventory run was tested on
Linux amd64 with Terraform 1.16.2 and Talos 1.15.0. Use a trusted, existing
Talos client configuration with access to the target node. Check its active
context and endpoints first. All reads use the native Talos Go client.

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
