# Disposable live VM acceptance test

This opt-in Linux test writes a real Talos machine configuration, consumes
storage and leaves disks for separate inspection. Never run it from public
CI. Use a dedicated test host or coordinate every writer as described in
[SECURITY.md](../SECURITY.md). Use a trusted checkout and a fresh private
directory. The script defaults to Terraform 1.16.2. For OpenTofu 1.13.14 set
`export TALOSHV_CLI=tofu` and use `registry.opentofu.org/dannysheehan/taloshv`
as the development override address. Use a new workspace for each run.
Both methods require Go 1.27.5, Bash, jq, OpenSSL and GNU
coreutils. Verify the Talos context and target host first.

From the repository root, set up the local build and development override
as in [the README](../README.md). Keep its absolute `TF_CLI_CONFIG_FILE`
and `TALOSCONFIG` paths. Set the CPU, memory and pool budgets from the
[VM guide](resources/virtual_machine.md) for your environment. Supply
`TF_VAR_node`, `TF_VAR_expected_hostname`, `TF_VAR_pool`, `TF_VAR_library`,
`TF_VAR_image`, `TF_VAR_digest`, `TF_VAR_link` and `TF_VAR_public_key`
as exported variables in a dedicated shell. Return to the repository root
before continuing.
 Use a trusted cloud image, a temporary public key
and an approved guest LAN. The example connects two NICs to that same LAN.
Only use this topology where it is appropriate.

```zsh
umask 077
repo=$PWD
testdir=$(mktemp -d)
cp examples/virtual-machine/main.tf "$testdir/"
cd "$testdir"
jq -n --arg name "tf-acc-$(openssl rand -hex 6)" '{
  name: $name, node: env.TF_VAR_node, expected_hostname: env.TF_VAR_expected_hostname,
  pool: env.TF_VAR_pool, library: env.TF_VAR_library, image: env.TF_VAR_image,
  digest: env.TF_VAR_digest, link: env.TF_VAR_link, public_key: env.TF_VAR_public_key,
  data_disks: [{name:"data",size_gib:1}],
  additional_network_interfaces: [{name:"secondary",link:env.TF_VAR_link}]
}' > test.auto.tfvars.json
unset TF_VAR_node TF_VAR_expected_hostname TF_VAR_pool TF_VAR_library
unset TF_VAR_image TF_VAR_digest TF_VAR_link TF_VAR_public_key TF_VAR_name
TALOSHV_EXCLUSIVE_WRITER=1 bash "$repo/scripts/acceptance.sh" preview
```

For larger images, set `disk_size_gib` in the JSON before previewing.
Inspect `create.plan.log` locally. Expect only one new 1-vCPU, 768 MiB VM
with an 8 GiB boot disk and a 1 GiB data disk. Run each phase separately,
checking results before proceeding.

```zsh
TALOSHV_EXCLUSIVE_WRITER=1 bash "$repo/scripts/acceptance.sh" create
TALOSHV_EXCLUSIVE_WRITER=1 bash "$repo/scripts/acceptance.sh" stop
TALOSHV_EXCLUSIVE_WRITER=1 bash "$repo/scripts/acceptance.sh" resize
TALOSHV_EXCLUSIVE_WRITER=1 bash "$repo/scripts/acceptance.sh" retire
```

Each write uses a new saved plan checked for the expected action, target and
test name. The script checks repeat plans, refuses an online resize, resizes
to 704 MiB while stopped, restarts and tests retained-volume protection.
Verify the devices and memory inside the guest before stopping and after
restarting. If a phase fails, keep the directory private and preserve state.
Inspect the guest and plan logs before attempting recovery. Do not repeat
creation after an interrupted apply. Check that unrelated host documents and
guests are unchanged. After retirement inspect the exact detached volumes
in the selected pool before deciding whether to reclaim them separately.

## Upgrade and admission checks

The acceptance script checks that the saved create plan contains a masked
host fingerprint. Use a build after alpha.4. Never print plan JSON to a log.

For an upgrade test, import the disposable guest with the previous release
in an isolated directory with a separate local state and the same inputs.
Verify a no-change plan with both builds. Never apply from this second
directory. Detach the temporary import there before continuing the lifecycle
in the original directory.

To test manual power overrides, pause after the stop phase. Start only the
test guest with Talos runtime controls. A plan with the persistent setting
still stopped should show no changes. Plan a change to running with the CPU
budget below total configured vCPUs. Expect rejection. Restore the original
budget and save a plan for the single update. Applying that plan under the
lower budget should also fail and leave the host configuration unchanged.
Restore the budget, replan and apply the reviewed update, then repeat the
stop phase before resizing.

## Parallel preview regression test

Use two fresh directories with separate local state, one for each CLI.
Use the same OS account and user cache. Leave `TALOSHV_EXCLUSIVE_WRITER`
unset and use a development build with preview locking. In each copy of the
VM example, add a second resource with a distinct resource label and guest
name on the same node. Keep the two resources independent. Use new guest
names with no retained disks.

Run the following in each directory with the corresponding CLI. Use a
test budget that fits both guests and repeat with both CLIs running at once.

```zsh
"$cli" plan -input=false -parallelism=1
"$cli" plan -input=false -parallelism=2
"$cli" plan -input=false
```

Expect two creates and no RPC failures. For two one-vCPU guests, lower
the local CPU budget to the current commitment plus one. Both previews
can still pass individually. At the current commitment both should fail
admission. Never apply these plans. Restore the original shell settings
and verify that the host configuration and guest inventory are unchanged.
