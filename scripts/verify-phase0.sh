#!/usr/bin/env bash
# Checks that the Phase 0 cloud foundations exist and match the code.
# Needs AWS credentials for a Nulldevice role. Prints no account details.
# Usage: scripts/verify-phase0.sh [--no-plan]
set -u
cd "$(git rev-parse --show-toplevel)"
REGION="${NULLDEVICE_REGION:-us-east-2}"
AWS="${AWS_CLI:-aws}"
fail=0
ok()  { echo "PASS $1"; }
bad() { echo "FAIL $1"; fail=1; }
check() { # description, command...
  local d="$1"; shift
  if "$@" >/dev/null 2>&1; then ok "$d"; else bad "$d"; fi
}
q() { $AWS --region "$REGION" --output text "$@" 2>/dev/null; }

# 1. Region fence: a call outside the three regions must be denied.
if $AWS ec2 describe-vpcs --region eu-central-1 >/dev/null 2>&1; then
  bad "call in eu-central-1 is denied"; else ok "call in eu-central-1 is denied"; fi

# 2. State bucket
bucket=$(scripts/tf.sh state-bucket 2>/dev/null)
if [ -n "$bucket" ]; then ok "state bucket exists"; else bad "state bucket exists"; fi
[ "$(q s3api get-bucket-versioning --bucket "${bucket:-x}" --query Status)" = "Enabled" ] \
  && ok "state bucket is versioned" || bad "state bucket is versioned"
[ "$(q s3api get-public-access-block --bucket "${bucket:-x}" --query 'PublicAccessBlockConfiguration.[BlockPublicAcls,IgnorePublicAcls,BlockPublicPolicy,RestrictPublicBuckets]' | tr -s '\t' ' ')" = "True True True True" ] \
  && ok "state bucket blocks public access" || bad "state bucket blocks public access"
check "state bucket is encrypted" q s3api get-bucket-encryption --bucket "${bucket:-x}"

# 3. Budgets
acct=$(q sts get-caller-identity --query Account)
for limit in 100 500 1000 2500; do
  n="nulldevice-monthly-$limit"
  got=$(q budgets describe-budget --account-id "$acct" --budget-name "$n" --query 'Budget.BudgetLimit.Amount')
  [ "${got%%.*}" = "$limit" ] && ok "budget $n has limit $limit USD" || bad "budget $n has limit $limit USD"
  subs=$(q budgets describe-notifications-for-budget --account-id "$acct" --budget-name "$n" --query 'length(Notifications)')
  [ "${subs:-0}" -ge 1 ] && ok "budget $n has an alarm" || bad "budget $n has an alarm"
done

# 4. Network
vpc=$(q ec2 describe-vpcs --filters Name=tag:Name,Values=nulldevice-dev Name=tag:Project,Values=nulldevice --query 'Vpcs[0].VpcId')
[ -n "$vpc" ] && [ "$vpc" != "None" ] && ok "VPC nulldevice-dev exists" || { bad "VPC nulldevice-dev exists"; vpc=none; }
priv=$(q ec2 describe-subnets --filters Name=vpc-id,Values="$vpc" Name=tag:Tier,Values=private --query 'length(Subnets)')
[ "${priv:-0}" -ge 2 ] && ok "at least two private subnets" || bad "at least two private subnets"
pubmap=$(q ec2 describe-subnets --filters Name=vpc-id,Values="$vpc" Name=map-public-ip-on-launch,Values=true --query 'length(Subnets)')
[ "$vpc" != none ] && [ "${pubmap:-1}" = "0" ] && ok "no subnet hands out public addresses" || bad "no subnet hands out public addresses"
nat=$(q ec2 describe-nat-gateways --filter Name=vpc-id,Values="$vpc" Name=state,Values=available --query 'length(NatGateways)')
[ "${nat:-0}" -ge 1 ] && ok "NAT gateway is available" || bad "NAT gateway is available"
pubinst=$(q ec2 describe-instances --filters Name=vpc-id,Values="$vpc" Name=instance-state-name,Values=pending,running,stopping,stopped --query 'length(Reservations[].Instances[?PublicIpAddress!=`null`][])')
[ "$vpc" != none ] && [ "${pubinst:-1}" = "0" ] && ok "no instance has a public address" || bad "no instance has a public address"

# 5. CI role
b=$(q iam get-role --role-name nulldevice-github-ci --query 'Role.PermissionsBoundary.PermissionsBoundaryArn')
case "$b" in */nulldevice-boundary) ok "role nulldevice-github-ci carries the boundary";; *) bad "role nulldevice-github-ci carries the boundary";; esac

# 6. No drift
if [ "${1:-}" != "--no-plan" ]; then
  for root in state dev; do
    scripts/tf.sh "$root" plan -detailed-exitcode -lock=false -input=false >/dev/null 2>&1 \
      && ok "plan for infra/$root shows no changes" || bad "plan for infra/$root shows no changes"
  done
fi
[ $fail -eq 0 ] && echo "OK: Phase 0 foundations verified"
exit $fail
