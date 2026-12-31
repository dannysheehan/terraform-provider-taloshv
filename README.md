# Terraform provider for Talos Hypervisor

[![Terraform Registry](https://img.shields.io/badge/Terraform_Registry-dannysheehan%2Ftaloshv-6441A5?logo=terraform&logoColor=white)](https://registry.terraform.io/providers/dannysheehan/taloshv/latest)
[![Provider checks](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml/badge.svg)](https://github.com/dannysheehan/terraform-provider-taloshv/actions/workflows/ci.yml)

Use Terraform or OpenTofu to inspect a Talos node and manage native UEFI
virtual machines. The provider talks directly to the Talos API. You can
start with [read-only inventory](docs/data-sources/host.md) without creating
a guest.

**[Terraform Registry](https://registry.terraform.io/providers/dannysheehan/taloshv/latest)**
· [Download beta.2](https://github.com/dannysheehan/terraform-provider-taloshv/releases/tag/v0.1.0-beta.2)
· [Verify the ZIP](docs/releases.md#verify-a-download)
· [Install and run](docs/getting-started.md)
· [Known limitations](#known-limitations)

This independent community provider is unaffiliated with Sidero Labs and
HashiCorp. The provider is in beta. See the
[provider overview](docs/index.md) for configuration and authentication.

## Features

| Capability | Status | What you can do |
| --- | --- | --- |
| Inventory | Supported | Read VM status, guest addresses, storage pools and content libraries with `taloshv_host`. |
| VM lifecycle | Supported | Create, gracefully stop, start and retire a guest. Recover an owned guest by importing its original ID. |
| Guest initialization | Supported | Supply an Ed25519 key, select a user, install packages and run a cloud-init script on first boot. |
| Hardware | Supported | Add blank data disks and extra NICs at creation. Resize CPU and memory while stopped. |
| Placement and checks | Supported | Select a node, pin an image digest and verify host identity, mounts, available space and resource budgets. |
| Windows and Linux arm64 clients | Experimental | Download packages for evaluation. See [test coverage](#compatibility-and-test-coverage). |
| Infrastructure provisioning | Unsupported | Supply existing pools, images and links. Choose the target node yourself. |
| Live hardware edits and migration | Unsupported | No hot-plug, online resize or host migration. |

## Architecture

```mermaid
flowchart TD
    cli["Terraform or OpenTofu"] --- state[("State backend")]
    cli --> provider["taloshv provider"]
    config["Local TALOSCONFIG"] --> provider
    provider -->|"Read inventory"| api["Talos API on selected node"]
    provider -->|"Preview changes and apply with write opt-in"| api
    api --> machine["Machine configuration"]
    machine --> hv["Talos Hypervisor"]
    api -->|"Guest power controls"| hv
    hv --> vm["UEFI guest"]
    library[("Content library")] -->|"Pinned boot image"| hv
    hv -->|"Boot and data disks"| pool[("Storage pool")]
    vm --- link["Existing host network link"]
```

The VM resource reads the active and persistent configuration, checks the
target and asks Talos to preview the change. Apply repeats the checks before
writing the whole machine configuration. Keep **one coordinated writer per
host**, including external controllers. Read the [safety model](SECURITY.md)
before granting access.

## Quick start

Terraform installs the provider from the public Registry. Pin the exact
prerelease in `required_providers` as shown below. Run `terraform init` and
`terraform validate` to check the installation without contacting Talos.

Before planning a VM, follow the [inventory walkthrough](docs/getting-started.md)
and keep `cli` and `TALOSCONFIG` set in that shell. For OpenTofu, also keep
the [verified ZIP mirror](docs/getting-started.md#install-the-github-zip)
configured for that session.

For a minimal guest, save the following as `main.tf` in **a new private
directory** separate from the guide's example directories. Replace the
sample IP, hostname, pool, library, image and link with existing values.
Choose an unused guest name and size the boot disk for the image's virtual size.

```hcl
terraform {
  required_providers {
    taloshv = {
      source  = "dannysheehan/taloshv"
      version = "= 0.1.0-beta.2"
    }
  }
}

variable "digest" { type = string }
variable "public_key" { type = string }

resource "taloshv_virtual_machine" "demo" {
  node              = "192.0.2.10"
  expected_hostname = "worker-1"
  name              = "demo-01"
  num_cpus          = 1
  memory_mib        = 768
  power_state       = "running"

  disk = {
    pool     = "guests"
    size_gib = 8
    library  = "images"
    image    = "ubuntu-24.04.img"
    digest   = var.digest
  }

  network_interface = { link = "eth0" }
  initialization    = { ssh_public_key = var.public_key }
}
```

In that directory, supply the verified SHA-256 digest and your public key.
Adjust these example ceilings to cover **all** defined guests on the node
and disk allocations in the selected pool, including the proposed guest.

```zsh
export TF_VAR_digest="sha256:REPLACE_WITH_VERIFIED_LOWERCASE_SHA256"
export TF_VAR_public_key="$(awk 'NR == 1 {print $1, $2}' "$HOME/.ssh/demo_ed25519.pub")"
export TALOSHV_MAX_CPUS=4 TALOSHV_MAX_MEMORY_MIB=4096 TALOSHV_MAX_POOL_GIB=48
"$cli" init -backend=false
"$cli" validate
"$cli" plan -out=create.tfplan
```

Review the target and confirm the plan creates exactly one VM. Once you
have exclusive access to host configuration and power controls, apply
the reviewed plan.

```zsh
TALOSHV_EXCLUSIVE_WRITER=1 "$cli" apply create.tfplan
"$cli" plan -detailed-exitcode
```

Expect the repeat plan to exit zero. Keep the directory and state for
future changes. See [guest login](docs/resources/virtual_machine.md#guest-login-and-ipv4-discovery)
and [graceful retirement](docs/resources/virtual_machine.md#retirement).

## Compatibility and test coverage

The [beta.2 Registry test](docs/resources/virtual_machine.md#validation-scope)
created an Ubuntu 24.04 VM, verified SSH, stopped it, resized RAM offline,
restarted it and destroyed it. Repeat plans were clean. The host configuration
matched its original contents after retirement.

| Component | Evidence |
| --- | --- |
| Talos 1.15.0 | Live inventory and VM lifecycle tests on a host with native hypervisor support. |
| Linux amd64 | Terraform 1.16.2 installed beta.2 from the Registry and matched live inventory against `talosctl`. Terraform and OpenTofu 1.13.14 installed the beta.1 package and ran single and parallel plans against Talos. |
| macOS Intel and Apple Silicon | Both CLIs installed the packages, validated the examples and loaded provider schemas in CI. |
| Windows amd64 and arm64 | Windows CI exercised mount path handling. Native CLI package tests are pending for both architectures. |
| Linux arm64 | Cross-compiled package. Native CLI tests are pending. |
| Ubuntu 24.04, Debian 13 and Rocky Linux 9 | Earlier live guest tests covered creation, stop, offline resize, restart and retirement. |
| Directory, local NVMe and NFS pools | Both CLIs passed beta.1 creation plans on all three. Live lifecycle testing used local storage. |

These results describe the configurations tested. A successful plan does
not verify that an image will boot or that a remote pool can sustain VM I/O.

## Known limitations

- **Host identity must be stable.** Create plans require a known IPv4 address,
  short hostname and VM name. The [host fingerprint](docs/resources/virtual_machine.md#host-identity-since-alpha5)
  catches a changed UUID but cannot distinguish clones sharing a UUID.
- **Capacity is checked per guest.** Two planned guests can each fit the last
  available vCPU. Apply checks again and can stop after one succeeds. Near
  capacity, [stage changes one guest at a time](docs/resources/virtual_machine.md#planning-more-than-one-guest).
- **The lock is local.** Configuration previews and writes share a writable
  user cache, even across nodes. Other accounts and controllers can bypass
  it. Talos has no atomic revision check for whole-configuration writes.
- **Create with the guest running.** Stop it in a separate apply before
  resizing CPU or RAM. Disks, NICs and initialization are fixed after creation.
- **Destroy retains all disks.** A retained disk blocks reuse of the guest
  name. Inspect attachments before reclaiming storage. There is no forced
  shutdown fallback or automatic adoption of unmanaged VMs.
- **Running does not guarantee SSH readiness.** The guest agent must report exactly one
  usable IPv4 address for discovery. Verify the host key independently.
- **Protect plans and state.** Startup scripts run as root and remain readable
  in plans, state and host configuration. Keep secrets out of scripts.
  Discard saved plans after upgrading and refresh state before applying.

## Roadmap

The [proposed path to v1.0](docs/roadmap.md#proposed-path-to-v10) prioritizes
state upgrades, recovery after interrupted writes and stable release packaging.
The initial scope keeps one coordinated writer per host and retains guest disks
on destroy.

## Documentation

| Task | Guide |
| --- | --- |
| Install and verify a release | [Getting started](docs/getting-started.md) · [Signing and packaging](docs/releases.md) |
| Inspect a host | [Host data source](docs/data-sources/host.md) · [Example](examples/host/main.tf) |
| Configure a VM | [Resource reference](docs/resources/virtual_machine.md) · [Full example](examples/virtual-machine/main.tf) |
| Operate and recover | [Safety model](SECURITY.md) · [Interrupted operations](docs/recovery.md) |
| Test and contribute | [Live acceptance tests](docs/acceptance.md) · [Contributing](CONTRIBUTING.md) · [License](LICENSE) |

## Try read-only inventory

For a source checkout, use the development override below. For a published
release, follow the [inventory walkthrough](docs/getting-started.md#inspect-one-host).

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

## AI-assisted development

The maintainer used OpenAI Codex to help write and review provider code,
develop and run tests, draft documentation, and build release automation.
The maintainer decides which changes to merge and which versions to release.
See [compatibility and test coverage](#compatibility-and-test-coverage) for
what has been tested and where validation is still pending.
