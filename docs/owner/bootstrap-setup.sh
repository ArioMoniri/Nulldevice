#!/usr/bin/env bash
# Run once, as an administrator of your AWS account (AWS CloudShell works).
# Creates three new things and changes nothing that already exists:
#   policy nulldevice-boundary, user nulldevice-agent, role nulldevice-bootstrap.
# It does not create an access key; do that in the console (see OWNER-TODO.md).
set -euo pipefail
cd "$(dirname "$0")"
ACCT=$(aws sts get-caller-identity --query Account --output text)
TAGS='Key=Project,Value=nulldevice Key=Env,Value=dev Key=Owner,Value=fleet'
TMPD=$(mktemp -d)
trap 'rm -rf "$TMPD"' EXIT
render() { sed "s/ACCOUNT_ID/${ACCT}/g" "$1" > "$TMPD/$1"; echo "file://$TMPD/$1"; }

aws iam create-policy --policy-name nulldevice-boundary \
  --policy-document "$(render boundary-policy.json)" --tags $TAGS

aws iam create-user --user-name nulldevice-agent --tags $TAGS
aws iam put-user-policy --user-name nulldevice-agent \
  --policy-name nulldevice-assume-bootstrap \
  --policy-document "$(render agent-user-policy.json)"

sleep 15   # a new user takes a moment before a role can name it

aws iam create-role --role-name nulldevice-bootstrap \
  --assume-role-policy-document "$(render bootstrap-role-trust.json)" \
  --permissions-boundary "arn:aws:iam::${ACCT}:policy/nulldevice-boundary" \
  --max-session-duration 3600 --tags $TAGS
aws iam attach-role-policy --role-name nulldevice-bootstrap \
  --policy-arn arn:aws:iam::aws:policy/AdministratorAccess

echo "Done. Next: create an access key for user nulldevice-agent in the console."

# To undo everything this script made:
#   aws iam list-access-keys --user-name nulldevice-agent   (delete each key)
#   aws iam delete-user-policy --user-name nulldevice-agent --policy-name nulldevice-assume-bootstrap
#   aws iam delete-user --user-name nulldevice-agent
#   aws iam detach-role-policy --role-name nulldevice-bootstrap --policy-arn arn:aws:iam::aws:policy/AdministratorAccess
#   aws iam delete-role --role-name nulldevice-bootstrap
#   aws iam delete-policy --policy-arn arn:aws:iam::<account>:policy/nulldevice-boundary
