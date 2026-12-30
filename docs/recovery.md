# Recover after an interrupted VM operation

A client timeout does not tell you whether Talos accepted a request.
Stop other writers and preserve the original state, lock information,
saved plans and diagnostic output in private storage. Do not reapply a
stale plan. Compare the host UUID, guest generation, persistent configuration,
active configuration, runtime status and attached volumes before any writes.

Use `terraform` or `tofu` consistently with the existing state. Read the
[import requirements](resources/virtual_machine.md#import-and-recovery) and
[exclusive writer requirements](../SECURITY.md).

| Interrupted operation | What to check |
| --- | --- |
| Create | If the guest exists but state was never written, use the original import ID. A matching name alone is insufficient. Check for retained disks even if no definition exists. |
| Stop | A runtime stop override can exist while persistent power is running. Refresh and inspect both values. If the requested stop is still outstanding, review a fresh stop plan with the original hardware. |
| Start | If both power values are running, review a refresh-only plan. If an override still holds the guest stopped, resolve that discrepancy before another write. |
| Resize | A persisted resize can make the old hardware fail ownership verification. Preserve the original state. Verify the new size and generation using a read-only import in a separate recovery directory. Never use that copy to apply changes. |
| Retirement | A missing definition can make refresh fail. Confirm the exact guest is absent from active and persistent documents and no volume remains attached before reconciling stale state. Never assume disks were deleted. |

For isolated inspection use a private copy of the matching configuration
with a local backend, no existing state and no write opt-in. Set the
original ID privately and import only the original generation. Do not let
two writable states manage one guest. Resolve mismatches before replacing
any state. After reconciliation review a fresh plan and require no
unexpected changes.

Automated tests simulate lost acknowledgements after a server-side change.
The live acceptance tests exercise isolated import and graceful power changes.
They do not cut network access or power to a shared host.
