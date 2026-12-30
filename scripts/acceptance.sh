#!/usr/bin/env bash
# Run inside a fresh private directory with only the example and test.auto.tfvars.json.
set -euo pipefail
umask 077
cli=${TALOSHV_CLI:-terraform}
[[ $cli == terraform || $cli == tofu ]] || exit 1
: "${TALOSCONFIG:?set the absolute Talos config path}"
: "${TF_CLI_CONFIG_FILE:?set the development provider override}"
: "${TALOSHV_EXCLUSIVE_WRITER:?coordinate writers before running}"
[[ $TALOSHV_EXCLUSIVE_WRITER == 1 ]]
unset TALOSHV_EXCLUSIVE_WRITER
example=$(cd "$(dirname "$0")/../examples/virtual-machine" && pwd)
cmp main.tf "$example/main.tf"
[[ $(stat -c %a .) == 700 && -z ${TF_WORKSPACE:-} && -z ${TF_DATA_DIR:-} ]]
if compgen -e | grep -E '^TF_(CLI_ARGS|VAR_|LOG)' > /dev/null; then
  echo "Remove Terraform variable, logging and argument overrides first" >&2
  exit 1
fi
for file in *.tf *.tf.json *.tfvars *.tfvars.json *.tofu *.tofu.json; do
  [[ ! -e $file || $file == main.tf || $file == test.auto.tfvars.json ]] || exit 1
done
name=$(jq -er '.name | select(test("^tf-acc-[a-f0-9]{12}$"))' test.auto.tfvars.json)
export CHECKPOINT_DISABLE=1
target=taloshv_virtual_machine.demo
step() {
  local label=$1 action=$2
  shift 2
  "$cli" plan -no-color -input=false -out="$label.tfplan" "$@" > "$label.plan.log" 2>&1
  "$cli" show -json "$label.tfplan" |
    jq -e --arg target "$target" --arg name "$name" --arg action "$action" '
      [.resource_changes[] | select(.mode == "managed")] as $r |
      ($r | length == 1) and $r[0].address == $target and
      ($r[0].change | .actions == [$action] and
        ($action != "create" or
          ((.after.host_fingerprint | test("^[a-f0-9]{64}$")) and .after_sensitive.host_fingerprint == true)) and
        (.before == null or .before.name == $name) and (.after == null or .after.name == $name))' >/dev/null
  echo "$label preview verified for $name ($action)"
  if [[ $phase == preview ]]; then return; fi
  TALOSHV_EXCLUSIVE_WRITER=1 "$cli" apply -input=false -no-color "$label.tfplan" > "$label.apply.log" 2>&1
  if [[ $action == delete ]]; then
    remaining=$("$cli" state list)
    [[ -z $remaining ]]
  else
    "$cli" plan -no-color -input=false -detailed-exitcode "$@" > "$label.repeat.log" 2>&1
  fi
  echo "$label verified"
}
phase=${1:-preview}
case "$phase" in
  preview|create)
    [[ ! -e terraform.tfstate && ! -e terraform.tfstate.backup ]]
    step create create ;;
  stop)
    if "$cli" plan -input=false -no-color -var=memory_mib=704 > running-resize.log 2>&1; then exit 1; fi
    grep -q 'Error: Unsupported VM edit' running-resize.log
    step stop update -var=power_state=stopped ;;
  resize)
    step resize update -var=power_state=stopped -var=memory_mib=704
    step restart update -var=memory_mib=704 ;;
  retire)
    # Destroy refresh also evaluates the current configuration. Match the
    # last applied size, including recovery after an interrupted test.
    memory=$("$cli" show -json | jq -er --arg name "$name" '
      .values.root_module.resources[] | select(.address=="taloshv_virtual_machine.demo" and .values.name==$name) | .values.memory_mib')
    [[ $memory == 704 || $memory == 768 ]]
    step retire delete -destroy -var="memory_mib=$memory"
    if "$cli" plan -input=false -no-color > retained.log 2>&1; then exit 1; fi
    grep -q 'retained disk collision' retained.log
    echo "Retained volumes for $name require separate inspection" ;;
  *) echo "Expected preview, create, stop, resize or retire" >&2; exit 1 ;;
esac
