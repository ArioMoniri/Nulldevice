#!/usr/bin/env bash
# Fails if a GitHub Actions workflow or a local action uses an action that
# is not pinned to a full commit SHA. Tags and branches can be moved; a SHA
# cannot. Finds `uses:` in block style, flow style and under quoted keys.
# Usage: scripts/check-pinned-actions.sh [directory]   (default: this repository)
set -u
cd "${1:-$(git rev-parse --show-toplevel)}"
fail=0
q="[\"']?"
while IFS= read -r f; do
  while IFS= read -r hit; do
    n=${hit%%:*}
    sed -n "${n}p" "$f" | grep -q '^[[:space:]]*#' && continue
    ref=$(printf '%s' "${hit#*:}" | sed -E "s/^${q}uses${q}[[:space:]]*:[[:space:]]*//; s/^[\"']//; s/[\"']\$//")
    case "$ref" in
      ./*) continue ;;                       # an action in this repository
      docker://*@sha256:*) continue ;;       # an image pinned by digest
    esac
    if ! printf '%s' "$ref" | grep -qE '@[0-9a-f]{40}$'; then
      echo "UNPINNED $f:$n: $ref"; fail=1
    fi
  done < <(grep -noE "(^|[[:space:]{,-])${q}uses${q}[[:space:]]*:[[:space:]]*(\"[^\"]*\"|'[^']*'|[^[:space:],}#]+)" "$f" | sed -E 's/^([0-9]+:)[[:space:]{,-]*/\1/')
  # A value on the following line would slip past the search above.
  while IFS= read -r hit; do
    echo "UNPINNED $f:${hit%%:*}: the action must be named on the same line as uses:"; fail=1
  done < <(grep -nE "(^|[[:space:]{,-])${q}uses${q}[[:space:]]*:[[:space:]]*([>|][-+]?[[:space:]]*)?(#.*)?\$" "$f")
done < <( { find .github -type f \( -name '*.yml' -o -name '*.yaml' \) 2>/dev/null; ls action.yml action.yaml 2>/dev/null; } | sort)
[ $fail -eq 0 ] && echo "OK: every action is pinned to a commit SHA"
exit $fail
