#!/usr/bin/env bash
# Fails if a file looks like it contains a credential.
# Usage: scripts/check-secrets.sh [directory]   (default: this repository)
set -u
if [ -n "${1:-}" ]; then
  cd "$1" && files=$(find . -type f -not -path './.git/*' | sort)
else
  cd "$(git rev-parse --show-toplevel)"
  files=$( { git ls-files; git ls-files --others --exclude-standard; } | sort -u | grep -v '^scripts/check-secrets.sh$')
fi
fail=0
scan() { # name, regex
  local hits
  hits=$(printf '%s\n' "$files" | xargs -r -d '\n' grep -nIE -- "$2" 2>/dev/null || true)
  # Print where, never the secret itself.
  if [ -n "$hits" ]; then echo "FOUND $1:"; echo "$hits" | cut -d: -f1,2; fail=1; fi
}
scan "AWS access key ID"       '(AKIA|ASIA)[0-9A-Z]{16}'
scan "AWS secret access key"   '(aws_secret_access_key|AWS_SECRET_ACCESS_KEY)[[:space:]]*[:=][[:space:]]*["'"'"']?[A-Za-z0-9/+]{40}'
scan "private key"             '-----BEGIN ([A-Z]+ )?PRIVATE KEY-----'
scan "GitHub token"            '(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{60,}'
scan "Polar token"             'polar_(oat|pat|at_o|rt_o)_[A-Za-z0-9]{20,}'
scan "webhook signing secret"  'whsec_[A-Za-z0-9+/=]{20,}'
scan "Stripe key"              '(sk|rk)_(live|test)_[A-Za-z0-9]{20,}'
scan "Slack token"             'xox[baprs]-[A-Za-z0-9-]{10,}'
scan "password in a URL"       '[a-z][a-z0-9+.-]*://[^/[:space:]:@]+:[^/[:space:]@]{6,}@'
[ $fail -eq 0 ] && echo "OK: no credentials found"
exit $fail
