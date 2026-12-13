#!/usr/bin/env bash
# Shows that device-firewall.sh closes what it says, on a real container.
# Needs root, Docker and iptables.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
inst="fwtest$$"; net="nulldevice-$inst"; image=${NULLDEVICE_TEST_IMAGE:-debian:stable-slim}
fail=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: wanted '$2', got '$3'"; fail=1; fi; }
cleanup() {
  docker stop -t 0 "$inst" >/dev/null 2>&1 || true
  scripts/device-firewall.sh "$inst" --remove >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null 2>&1 || true
  [ -n "${srv:-}" ] && kill "$srv" 2>/dev/null || true
}
trap cleanup EXIT
docker network create --label nulldevice=1 -o com.docker.network.bridge.enable_icc=false "$net" >/dev/null
gw=$(docker network inspect -f '{{(index .IPAM.Config 0).Gateway}}' "$net")
python3 -m http.server 18765 --bind 0.0.0.0 >/dev/null 2>&1 & srv=$!
docker run -d --rm --name "$inst" --network "$net" "$image" sleep 300 >/dev/null
sleep 1
reach() { docker exec "$inst" timeout 3 bash -c "</dev/tcp/$1/$2" 2>/dev/null && echo open || echo closed; }
check "before: a device can reach a service on the host"   "open"   "$(reach "$gw" 18765)"
scripts/device-firewall.sh "$inst" >/dev/null
check "after: the host is closed to the device"             "closed" "$(reach "$gw" 18765)"
check "after: the rule for the metadata address is in place" "yes" "$(iptables -S DOCKER-USER | grep -q -- "-d 169.254.0.0/16 .*nulldevice $inst" && echo yes || echo no)"
scripts/device-firewall.sh >/dev/null   # no name: every device network
check "running it twice adds nothing twice"                  "1" "$(iptables -S INPUT | grep -c -- "nulldevice $inst\" -j DROP")"
scripts/device-firewall.sh "$inst" --remove >/dev/null
check "after removal the host is reachable again"            "open"   "$(reach "$gw" 18765)"
check "after removal no rule is left"                        "0" "$( { iptables -S INPUT; iptables -S DOCKER-USER; } | grep -c "nulldevice $inst" || true)"
[ $fail -eq 0 ] && echo "OK: the device firewall works"
exit $fail
