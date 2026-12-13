#!/usr/bin/env bash
# Proves each CI check fails on a bad sample and passes on this repository.
# Bad samples are built here at run time, in pieces, so that this file does
# not itself trip the checks.
set -u
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
fail=0
expect() { # fail|pass, label, command...
  local want="$1" label="$2"; shift 2
  "$@" > "$tmp/out" 2>&1; local rc=$?
  if { [ "$want" = fail ] && [ $rc -ne 0 ]; } || { [ "$want" = pass ] && [ $rc -eq 0 ]; }; then
    echo "PASS $label (exit $rc): $(grep -m1 -E 'FOUND|UNPINNED|TOO NEW|UNKNOWN|OK' "$tmp/out")"
  else
    echo "FAIL $label: wanted $want, got exit $rc"; sed 's/^/    /' "$tmp/out"; fail=1
  fi
}
sample() { mkdir -p "$tmp/$1/.github/workflows" "$tmp/$1/ci" "$tmp/$1/infra"; echo "$tmp/$1"; }

# Unpinned action: a tag instead of a SHA.
d=$(sample unpinned)
printf 'jobs:\n  a:\n    steps:\n      - uses: actions/checkout@v7\n' > "$d/.github/workflows/x.yml"
expect fail "unpinned action is rejected" scripts/check-pinned-actions.sh "$d"

d=$(sample flow)
printf 'jobs:\n  a:\n    steps:\n      - { name: x, uses: actions/checkout@v7 }\n' > "$d/.github/workflows/x.yml"
expect fail "unpinned action in flow style is rejected" scripts/check-pinned-actions.sh "$d"
d=$(sample quotedkey)
printf 'jobs:\n  a:\n    steps:\n      - "uses": "actions/checkout@v7"\n' > "$d/.github/workflows/x.yml"
expect fail "unpinned action under a quoted key is rejected" scripts/check-pinned-actions.sh "$d"
d=$(sample composite)
mkdir -p "$d/.github/actions/a/b"
printf 'runs:\n  using: composite\n  steps:\n    - uses: actions/checkout@main\n' > "$d/.github/actions/a/b/action.yaml"
expect fail "unpinned action inside a local action is rejected" scripts/check-pinned-actions.sh "$d"

d=$(sample nextline)
printf 'jobs:\n  a:\n    steps:\n      - uses:\n          actions/checkout@v7\n' > "$d/.github/workflows/x.yml"
expect fail "unpinned action written on the next line is rejected" scripts/check-pinned-actions.sh "$d"

# Leaked secrets.
d=$(sample secret)
printf 'key = "%s%s"\n' "AKIA" "ABCDEFGHIJKLMNOP" > "$d/a.txt"
printf '%s BEGIN RSA PRIVATE KEY%s\n' "-----" "-----" > "$d/b.pem"
printf 'token: %s_%s\n' "ghp" "0123456789abcdefghijklmnopqrstuvwxyzAB" > "$d/c.yml"
expect fail "leaked credential is rejected" scripts/check-secrets.sh "$d"

# Private details.
d=$(sample private)
printf 'arn:aws:iam::%s%s:role/x\n' "123456" "789012" > "$d/a.txt"
expect fail "account ID is rejected" scripts/check-no-private.sh "$d"
d=$(sample private2)
printf 'contact: owner%sreal-company.io\n' "@" > "$d/a.txt"
expect fail "email address is rejected" scripts/check-no-private.sh "$d"

# A match is reported by file and line only: the logs are public.
if grep -q "real-company" "$tmp/out"; then echo "FAIL the private-details check printed what it found"; fail=1; else echo "PASS findings are reported by place, not content"; fi
# Secrets hidden in a binary file, and secrets that only exist in history.
d=$(sample binary)
printf 'x\0y %s%s\n' "AKIA" "ABCDEFGHIJKLMNOP" > "$d/blob.bin"
expect fail "credential inside a binary file is rejected" scripts/check-secrets.sh "$d"
d=$(sample history); (
  cd "$d" && git init -q && git config user.email t@example.com && git config user.name t && git config commit.gpgsign false
  echo ok > a.txt && git add a.txt && git commit -qm first
  printf 'key = "%s%s"\narn:aws:iam::%s%s:role/x\n' "AKIA" "ABCDEFGHIJKLMNOP" "123456" "789012" > a.txt && git commit -qam leak
  echo ok > a.txt && git commit -qam "remove it"
)
expect pass "clean tree passes without history" scripts/check-secrets.sh "$d"
expect fail "credential removed in a later commit is rejected" env CHECK_RANGE=HEAD~2..HEAD scripts/check-secrets.sh "$d"
expect fail "account ID removed in a later commit is rejected" env CHECK_RANGE=HEAD~2..HEAD scripts/check-no-private.sh "$d"

# Dependency younger than the cooldown: a provider version released today
# cannot exist yet, so use the newest release and a cooldown longer than
# any release is old. Then the real policy on a real too-new release.
d=$(sample young)
printf 'provider "registry.opentofu.org/hashicorp/aws" {\n  version = "6.75.0"\n}\n' > "$d/infra/.terraform.lock.hcl"
printf 'COOLDOWN_DAYS=14\n' > "$d/ci/tools.env"
if [ $(( ( $(date -u +%s) - $(date -u -d 2026-12-03 +%s) ) / 86400 )) -lt 14 ]; then
  expect fail "provider younger than the cooldown is rejected" scripts/check-cooldown.sh "$d"
else
  printf 'COOLDOWN_DAYS=100000\n' > "$d/ci/tools.env"
  expect fail "provider younger than the cooldown is rejected" scripts/check-cooldown.sh "$d"
fi
d=$(sample nodate)
printf 'provider "registry.opentofu.org/hashicorp/aws" {\n  version = "0.0.0-does-not-exist"\n}\n' > "$d/infra/.terraform.lock.hcl"
expect fail "dependency with no release date is rejected" scripts/check-cooldown.sh "$d"

# Container images: pinned by digest, and the digest old enough.
d=$(sample image)
printf 'FROM golang:1.24-bookworm\n' > "$d/Dockerfile"
expect fail "container image without a digest is rejected" scripts/check-cooldown.sh "$d"
d=$(sample youngimage)
grep -m1 '^FROM ' Dockerfile > "$d/Dockerfile"
printf 'COOLDOWN_DAYS=100000\n' > "$d/ci/tools.env"
expect fail "container image younger than the cooldown is rejected" scripts/check-cooldown.sh "$d"

# The repository itself passes all four.
expect pass "repository: actions pinned"      scripts/check-pinned-actions.sh
expect pass "repository: no credentials"      scripts/check-secrets.sh
expect pass "repository: no private details"  scripts/check-no-private.sh
expect pass "repository: cooldown respected"  scripts/check-cooldown.sh
[ $fail -eq 0 ] && echo "OK: all checks behave"
exit $fail
