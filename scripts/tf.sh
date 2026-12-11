#!/usr/bin/env bash
# Runs OpenTofu for one root under infra/ with the remote state configured.
# Nothing private is stored in the repository: the state bucket is found by
# its tags, the alarm email comes from NULLDEVICE_ALARM_EMAIL, and the
# repository name from the git remote.
#   scripts/tf.sh state-bucket          print the state bucket name
#   scripts/tf.sh bootstrap             first run only: create the state bucket
#   scripts/tf.sh <state|dev> <tofu arguments...>
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
REGION="${NULLDEVICE_REGION:-us-east-2}"
AWS="${AWS_CLI:-aws}"
TOFU="${TOFU:-tofu}"

find_bucket() {
  $AWS --region "$REGION" resourcegroupstaggingapi get-resources \
    --resource-type-filters s3:bucket \
    --tag-filters Key=Project,Values=nulldevice Key=Purpose,Values=tofu-state \
    --query 'ResourceTagMappingList[0].ResourceARN' --output text 2>/dev/null \
    | sed -n 's/^arn:aws:s3:::\(nulldevice-.*\)$/\1/p'
}

export TF_VAR_alarm_email="${NULLDEVICE_ALARM_EMAIL:-}"
if [ -z "${TF_VAR_github_repository:-}" ]; then
  TF_VAR_github_repository=$(git remote get-url origin 2>/dev/null | sed -E 's#\.git$##; s#^.*[:/]([^/]+/[^/]+)$#\1#')
  export TF_VAR_github_repository
fi

cmd="${1:?usage: tf.sh <state-bucket|bootstrap|state|dev> ...}"; shift
case "$cmd" in
  state-bucket)
    b=$(find_bucket); [ -n "$b" ] || exit 1; echo "$b" ;;
  bootstrap)
    b=$(find_bucket)
    if [ -n "$b" ]; then echo "state bucket already exists"; exit 0; fi
    b="nulldevice-tfstate-$(od -An -N5 -tx1 /dev/urandom | tr -d ' \n')"
    cd infra/state
    # Chicken and egg: create the bucket with local state, then move the
    # state into the bucket it describes.
    printf 'terraform {\n  backend "local" {}\n}\n' > backend_override.tf
    trap 'rm -f backend_override.tf' EXIT
    $TOFU init -input=false -reconfigure >/dev/null
    $TOFU apply -input=false -auto-approve -var "state_bucket_name=$b"
    rm -f backend_override.tf
    $TOFU init -input=false -migrate-state -force-copy -backend-config="bucket=$b" >/dev/null
    rm -f terraform.tfstate terraform.tfstate.backup
    echo "state moved into the bucket" ;;
  state|dev)
    b=$(find_bucket); [ -n "$b" ] || { echo "no state bucket; run: scripts/tf.sh bootstrap" >&2; exit 1; }
    cd "infra/$cmd"
    export TF_VAR_state_bucket_name="$b"
    $TOFU init -input=false -reconfigure -backend-config="bucket=$b" >/dev/null
    exec $TOFU "$@" ;;
  *) echo "unknown command: $cmd" >&2; exit 2 ;;
esac
