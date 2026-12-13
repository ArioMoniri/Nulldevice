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
# 4. Container images in Dockerfiles: pinned by digest, and the image
# built long enough ago. The build date comes from the registry (Docker
# Hub, or Google's mirror of it when Docker Hub refuses).
image_created() { # repository (library/golang), digest
  python3 - "$1" "$2" <<'PY'
import json, sys, urllib.request
repo, digest = sys.argv[1:3]
accept = ", ".join(["application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json",
                    "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"])
def get(url, headers):
    return json.load(urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=30))
def created(host, headers):
    m = get("https://%s/v2/%s/manifests/%s" % (host, repo, digest), dict(headers, Accept=accept))
    if "manifests" in m:
        sub = next(x["digest"] for x in m["manifests"] if x.get("platform", {}).get("os") == "linux" and x["platform"].get("architecture") == "amd64")
        m = get("https://%s/v2/%s/manifests/%s" % (host, repo, sub), dict(headers, Accept=accept))
    return get("https://%s/v2/%s/blobs/%s" % (host, repo, m["config"]["digest"]), headers)["created"]
try:
    token = get("https://auth.docker.io/token?service=registry.docker.io&scope=repository:%s:pull" % repo, {})["token"]
    print(created("registry-1.docker.io", {"Authorization": "Bearer " + token}))
except Exception:
    try:
        print(created("mirror.gcr.io", {}))
    except Exception:
        pass
PY
}
for f in $(find . -name 'Dockerfile*' -not -path './.git/*' | sort); do
  while read -r ref; do
    case "$ref" in
      scratch|build|*@sha256:*) ;;
      *) echo "UNPINNED $f: image $ref has no digest"; fail=1; continue ;;
    esac
    case "$ref" in scratch|build) continue ;; esac
    name="${ref%@*}"; name="${name##*\}/}"; name="${name%%:*}"
    case "$name" in */*) ;; *) name="library/$name" ;; esac
    judge "image $name@${ref##*@}" "$(image_created "$name" "${ref##*@}" </dev/null)"
  done < <(sed -nE 's/^FROM[[:space:]]+(--[^[:space:]]+[[:space:]]+)*([^[:space:]]+).*/\2/p' "$f")
done
[ $fail -eq 0 ] && echo "OK: every dependency is older than $days days"
exit $fail
