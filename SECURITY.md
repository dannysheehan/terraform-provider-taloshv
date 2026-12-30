# Security

Use **Security → Report a vulnerability** on GitHub for private reports.
This project is experimental. Only the default branch receives fixes.

Use separate, least-privileged Talos contexts for inventory and VM
management. The inventory data source only reads hostname, VM, pool and
content library status. The VM resource needs privileged access to read
active and persistent machine configurations, preview and apply configuration,
read host capacity and control guest power. Treat that access as host administrator
access even during planning. Run only trusted configurations and provider binaries.

## Single-writer requirement

Talos 1.15 accepts a whole machine configuration. The provider builds the
change in memory, verifies a serialization round trip and checks the server's
no-reboot dry-run diff. It checks host identity, active and persistent versions
and configuration contents again before applying. It also verifies the resulting
configuration. No machine configuration is saved in provider state.

**A race remains between the final check and the write.** The API has no
compare-and-swap field. The local lock coordinates provider processes
sharing one user cache directory. Builds after alpha.5 take that same lock
for configuration previews, including across different nodes. A preview
requires a writable user cache and does not require write opt-in. Each
write holds the lock through its own preview and verification. Inventory
and refresh reads remain independent. Other accounts, automation, Vagrant, Omni,
talosctl, other Terraform states and full host applies may bypass that lock.
Use one coordinated writer and ensure subsequent host applies preserve VM,
storage and network documents. Do not enable writes where those conditions
cannot be met. After a crash, check for active previews and writers before clearing a stale
`terraform-provider-taloshv/writer.lock` directory under the user cache.

VM ownership checks detect accidental replacement. They cannot protect
against a privileged actor copying or forging an entire machine document.
Protect Terraform state, backups and saved plans. They contain inventory,
public keys and VM identifiers. Keep client credentials and private keys
outside Terraform. Avoid trace logs on real infrastructure.

Never upload credentials, configurations, state, plans or private inventory
to issues, pull requests or CI. Use synthetic reproductions.

## Guest initialization

Startup scripts execute as root in the guest. Review changes before applying
them and never interpolate untrusted values. The sensitive Terraform flag
masks normal CLI output. The script is still readable in state, saved plans
and Talos machine configuration. Do not embed credentials or tokens.
Use a fresh username and trusted images and package repositories.
The guest agent supplies network addresses. Independently authenticate the
SSH host key before sending any commands or credentials.
