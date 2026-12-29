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
| `virtual_machines` | map of objects | VM names mapped to observed `power_state`, `stage` and boolean `restart_pending` |
| `storage_pools` | map of strings | Pool names mapped to phases |
| `content_libraries` | map of strings | Library names mapped to phases |

A successful list with no entries returns an empty map. A failed query
returns a diagnostic and discards the results. Reads share a 30-second
timeout. These are successive observations. Missing runtime status does
not establish that a VM name is free or that a persistent definition is gone.

[Complete example](../../examples/host/main.tf)
