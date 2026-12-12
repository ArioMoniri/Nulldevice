#!/usr/bin/env bash
# Run as an administrator of your AWS account (AWS CloudShell works), from
# this directory. Publishes boundary-policy.json as the new default version
# of the policy nulldevice-boundary. Changes nothing else.
#
# Undo: the previous version stays stored. The script prints the command
# that switches back to it.
set -euo pipefail
cd "$(dirname "$0")"
ACCT=$(aws sts get-caller-identity --query Account --output text)
ARN="arn:aws:iam::${ACCT}:policy/nulldevice-boundary"
PREV=$(aws iam get-policy --policy-arn "$ARN" --query Policy.DefaultVersionId --output text)

# IAM keeps at most five versions; remove the oldest unused one if full.
COUNT=$(aws iam list-policy-versions --policy-arn "$ARN" --query 'length(Versions)' --output text)
if [ "$COUNT" -ge 5 ]; then
  OLD=$(aws iam list-policy-versions --policy-arn "$ARN" \
    --query 'sort_by(Versions[?IsDefaultVersion==`false`], &CreateDate)[0].VersionId' --output text)
  echo "Five versions stored; deleting the oldest unused one ($OLD)."
  aws iam delete-policy-version --policy-arn "$ARN" --version-id "$OLD"
fi

sed "s/ACCOUNT_ID/${ACCT}/g" boundary-policy.json > /tmp/nulldevice-boundary.json
NEW=$(aws iam create-policy-version --policy-arn "$ARN" \
  --policy-document file:///tmp/nulldevice-boundary.json --set-as-default \
  --query PolicyVersion.VersionId --output text)
echo "nulldevice-boundary is now at $NEW (was $PREV)."
echo "To go back: aws iam set-default-policy-version --policy-arn <the policy ARN> --version-id $PREV"
