# Security

Use **Security → Report a vulnerability** on GitHub for private reports.
This project is experimental. Only the default branch receives fixes.

Treat the Talos client as privileged. Use a least-privileged context with
read access to hostname, VM, storage pool and content library statuses.
The provider does not read persistent machine configuration. Terraform
plans and state can contain host addresses, guest names and storage inventory.
Protect them and avoid trace logs on real infrastructure.

Never upload credentials, configurations, state, plans or private inventory
to issues, pull requests or CI. Use synthetic reproductions.
