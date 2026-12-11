#!/usr/bin/env bash
# Fails if tracked or staged files contain operator-private details:
# AWS account IDs, AWS access key IDs, or email addresses.
# Placeholders such as ACCOUNT_ID and addresses at example.com are fine.
# Usage: scripts/check-no-private.sh [directory]   (default: this repository)
set -u
if [ -n "${1:-}" ]; then
  cd "$1" && files=$(find . -type f -not -path './.git/*' | sort)
else
  cd "$(git rev-parse --show-toplevel)"
  files=$( { git ls-files; git ls-files --others --exclude-standard; } | sort -u | grep -v '^scripts/check-no-private.sh$' | grep -v '^LICENSE$')
fi
fail=0
scan() { # name, regex
  local hits
  hits=$(printf '%s\n' "$files" | xargs -r -d '\n' grep -nIE -- "$2" 2>/dev/null | grep -vE 'example\.(com|org)|noreply@' || true)
  if [ -n "$hits" ]; then echo "FOUND $1:"; echo "$hits" | cut -c1-80; fail=1; fi
}
scan "AWS account ID"    '(^|[^0-9])[0-9]{12}([^0-9]|$)'
scan "AWS access key ID" '(AKIA|ASIA)[0-9A-Z]{16}'
scan "email address"     '[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'
[ $fail -eq 0 ] && echo "OK: no private details found"
exit $fail
