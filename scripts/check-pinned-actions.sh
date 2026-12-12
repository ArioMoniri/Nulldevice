#!/usr/bin/env bash
# Fails if a GitHub Actions workflow uses an action that is not pinned to a
# full commit SHA. Tags and branches can be moved; a SHA cannot.
# Usage: scripts/check-pinned-actions.sh [directory]   (default: this repository)
set -u
cd "${1:-$(git rev-parse --show-toplevel)}"
fail=0
shopt -s nullglob
for f in .github/workflows/*.yml .github/workflows/*.yaml .github/actions/*/action.yml; do
  while IFS= read -r line; do
    ref=$(printf '%s' "$line" | sed -E 's/^[0-9]+:[[:space:]-]*uses:[[:space:]]*//; s/[[:space:]]*(#.*)?$//; s/^["'"'"']//; s/["'"'"']$//')
    case "$ref" in
      ./*) continue ;;                       # an action in this repository
      docker://*@sha256:*) continue ;;       # an image pinned by digest
    esac
    if ! printf '%s' "$ref" | grep -qE '@[0-9a-f]{40}$'; then
      echo "UNPINNED $f:${line%%:*}: $ref"; fail=1
    fi
  done < <(grep -nE '^[[:space:]-]*uses:' "$f")
done
[ $fail -eq 0 ] && echo "OK: every action is pinned to a commit SHA"
exit $fail
