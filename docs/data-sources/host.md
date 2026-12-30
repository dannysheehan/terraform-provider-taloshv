---
description: |-
  Read the guests, storage pools and content libraries on one Talos node.
---

# taloshv_host

Observe one Talos node. The provider reads the hostname first and stops on
a mismatch. The hostname check complements authenticated Talos transport.
It does not establish an immutable host identity.

| Argument | Type | Meaning |
| --- | --- | --- |
| `node` | string | Required target IPv4 address, reached via the client context endpoints |
| `expected_hostname` | string | Required exact short hostname |

Set `TALOSCONFIG` to one absolute client configuration file path.

| Computed attribute | Type | Meaning |
| --- | --- | --- |
| `virtual_machines` | map of objects | VM names mapped to observed `power_state`, `stage`, boolean `restart_pending` and nullable `ipv4_address` |
| `storage_pools` | map of strings | Pool names mapped to phases |
| `content_libraries` | map of strings | Library names mapped to phases |

The IP is the single usable IPv4 address reported by the running guest agent. Missing or ambiguous results return null. Treat guest addresses as untrusted.

A successful list with no entries returns an empty map. A failed query
returns a diagnostic and discards the results. Reads share a 30-second
timeout. These are successive observations. Missing runtime status does
not establish that a VM name is free or that a persistent definition is gone.

[Complete example](https://github.com/dannysheehan/terraform-provider-taloshv/blob/main/examples/host/main.tf)
