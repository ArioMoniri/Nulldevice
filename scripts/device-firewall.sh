#!/usr/bin/env bash
# Keeps container devices away from everything but the internet.
#
# The device network already stops devices from reaching each other. This
# adds host firewall rules so a device also cannot reach the host itself,
# the host's private network, or a cloud metadata address. Run it as root
# on the machine that runs Docker, once after each boot (the rules do not
# survive a restart) and before taking customers.
#
# Usage: scripts/device-firewall.sh [instance] [--remove]
#   With no instance, every device network on this machine is covered
#   (the control plane makes its network when it starts, so start it
#   once first). An instance name limits it to nulldevice-<instance>,
#   making that network if it is missing.
set -euo pipefail
instance="" remove=0
for a in "$@"; do case "$a" in --remove) remove=1 ;; *) instance=$a ;; esac; done
case "$instance" in *[!a-z0-9-]*) echo "instance must be lower-case letters, digits and dashes" >&2; exit 2 ;; esac
if [ -z "$instance" ]; then
  nets=$(docker network ls --filter label=nulldevice=1 --format '{{.Name}}')
  [ -n "$nets" ] || { echo "no device network found: start the control plane once, then run this again" >&2; exit 1; }
  for n in $nets; do "$0" "${n#nulldevice-}" $([ $remove -eq 1 ] && echo --remove); done
  exit 0
fi
net="nulldevice-$instance"

if ! docker network inspect "$net" >/dev/null 2>&1; then
  [ $remove -eq 1 ] && { echo "no network $net: nothing to remove"; exit 0; }
  docker network create --label nulldevice=1 -o com.docker.network.bridge.enable_icc=false "$net" >/dev/null
fi
subnet=$(docker network inspect -f '{{(index .IPAM.Config 0).Subnet}}' "$net")
case "$subnet" in */*) ;; *) echo "could not read the subnet of $net" >&2; exit 1 ;; esac

rule() { # chain, rule...
  local chain=$1; shift
  if [ $remove -eq 1 ]; then
    while iptables -C "$chain" "$@" 2>/dev/null; do iptables -D "$chain" "$@"; done
  elif ! iptables -C "$chain" "$@" 2>/dev/null; then
    iptables -I "$chain" "$@"
  fi
}
note="nulldevice $instance"
# Through the host to somewhere else: no private ranges, no link-local
# (which holds the cloud metadata address).
for dst in 169.254.0.0/16 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 100.64.0.0/10; do
  rule DOCKER-USER -s "$subnet" -d "$dst" -m comment --comment "$note" -j DROP
done
# To the host itself (its API, its SSH, anything listening on the bridge).
# Answers to connections the host opened are still let through; that rule
# is inserted last so that it sits first.
rule INPUT -s "$subnet" -m comment --comment "$note" -j DROP
rule INPUT -s "$subnet" -m conntrack --ctstate RELATED,ESTABLISHED -m comment --comment "$note" -j ACCEPT
[ $remove -eq 1 ] && echo "removed the rules for $net ($subnet)" || echo "devices on $net ($subnet) can reach the internet only"
