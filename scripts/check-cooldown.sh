#!/usr/bin/env bash
# Fails if a pinned dependency was released less than COOLDOWN_DAYS ago.
# New releases get time for problems (or a compromise) to surface before we
# adopt them. Checked: pinned GitHub Actions, OpenTofu providers in lock
# files, and the tools in ci/tools.env. A date that cannot be found is a
# failure, not a pass.
# Usage: scripts/check-cooldown.sh [directory]   (default: this repository)
set -u
cd "${1:-$(git rev-parse --show-toplevel)}"
[ -f ci/tools.env ] && . ci/tools.env
days="${COOLDOWN_DAYS:-14}"
now=$(date -u +%s)
fail=0
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

judge() { # what, release date (anything `date -d` reads, or empty)
  local t age
  if [ -z "$2" ] || ! t=$(date -u -d "$2" +%s 2>/dev/null); then
    echo "UNKNOWN  $1: no release date found"; fail=1; return
  fi
  age=$(( (now - t) / 86400 ))
  if [ "$age" -lt "$days" ]; then echo "TOO NEW  $1: released $age days ago, cooldown is $days"; fail=1
  else echo "ok       $1: released $age days ago"; fi
}
last_modified() { curl -fsSIL --max-time 30 "$1" 2>/dev/null | tr -d '\r' | sed -n 's/^[Ll]ast-[Mm]odified: //p' | tail -1; }

# 1. GitHub Actions pinned by SHA: the commit date.
shopt -s nullglob
git init -q "$tmp/g"
for ref in $(grep -shoE 'uses:[[:space:]]*[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}' /dev/null .github/workflows/*.yml .github/workflows/*.yaml | sed -E 's/uses:[[:space:]]*//' | sort -u); do
  repo=$(printf '%s' "${ref%@*}" | cut -d/ -f1,2); sha="${ref#*@}"
  d=$(git -C "$tmp/g" fetch -q --depth 1 "https://github.com/$repo" "$sha" </dev/null 2>/dev/null && git -C "$tmp/g" show -s --format=%cI FETCH_HEAD)
  judge "action $ref" "$d"
done

# 2. OpenTofu providers in lock files: the release's checksum file date.
for lock in $(find . -name .terraform.lock.hcl -not -path '*/.terraform/*' | sort); do
  awk '/^provider /{gsub(/"/,"",$2); p=$2} /^[[:space:]]*version[[:space:]]*=/{gsub(/"/,"",$3); print p, $3}' "$lock"
done | sort -u | while read -r addr ver; do
  name="${addr##*/}"
  echo "$addr $ver $(</dev/null last_modified "https://github.com/opentofu/terraform-provider-$name/releases/download/v$ver/terraform-provider-${name}_${ver}_SHA256SUMS")"
done > "$tmp/providers"
while read -r addr ver d; do judge "provider $addr $ver" "$d"; done < "$tmp/providers"

# 3. Tools
if [ -n "${TOFU_VERSION:-}" ]; then
  judge "tofu $TOFU_VERSION" "$(last_modified "https://packages.opentofu.org/opentofu/tofu/any/pool/any/main/t/tofu/tofu_${TOFU_VERSION}_amd64.deb")"
fi
[ $fail -eq 0 ] && echo "OK: every dependency is older than $days days"
exit $fail
