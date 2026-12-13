#!/usr/bin/env bash
# End-to-end check of a Linux device: builds the binary, starts the control
# plane, drives one real container through the CLI and the MCP server, and
# confirms nothing is left running afterwards. Needs Go and Docker.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d)
bin="$tmp/nulldevice"
go build -o "$bin" ./cmd/nulldevice

export NULLDEVICE_TOKEN="e2e-token-$RANDOM-$RANDOM-$RANDOM-$RANDOM"
export NULLDEVICE_LISTEN="127.0.0.1:${NULLDEVICE_E2E_PORT:-8099}"
export NULLDEVICE_URL="http://$NULLDEVICE_LISTEN"
export NULLDEVICE_DATA_DIR="$tmp/data"
export NO_PROXY="127.0.0.1,localhost" no_proxy="127.0.0.1,localhost"

"$bin" serve > "$tmp/serve.log" 2>&1 &
server=$!
cleanup() {
  kill -TERM "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true
  # Each run has its own instance name and so its own device network.
  [ -f "$tmp/data/instance" ] && docker network rm "nulldevice-$(cat "$tmp/data/instance")" >/dev/null 2>&1 || true
}
trap cleanup EXIT
for _ in $(seq 50); do curl -fs "$NULLDEVICE_URL/healthz" >/dev/null 2>&1 && break; sleep 0.1; done

fail=0
check() { # description, expected, actual
  if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: wanted '$2', got '$3'"; fail=1; fi
}

id=$("$bin" create linux 120)
check "a device is created"            "dev_" "${id:0:4}"
check "commands run on Linux"          "Linux" "$("$bin" exec "$id" -- uname -s)"
echo "hello from the host" > "$tmp/in.txt"
"$bin" push "$id" "$tmp/in.txt" /work/in.txt
"$bin" exec "$id" -- sh -c 'tr a-z A-Z < /work/in.txt > /work/out.txt'
check "files go in and come back"      "HELLO FROM THE HOST" "$("$bin" pull "$id" /work/out.txt -)"
set +e; "$bin" exec "$id" -- sh -c 'exit 7'; code=$?; set -e
check "exit codes pass through"        "7" "$code"
reply=$(printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"device_exec","arguments":{"device_id":"'"$id"'","command":["echo","via mcp"]}}}' | "$bin" mcp)
case "$reply" in *'via mcp'*'"isError":false'*) got=ok ;; *) got="$reply" ;; esac
check "an agent can run a command over MCP" "ok" "$got"
reply=$(curl -s -X POST "$NULLDEVICE_URL/mcp" -H "Authorization: Bearer $NULLDEVICE_TOKEN" -H 'Content-Type: application/json' -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"device_exec","arguments":{"device_id":"'"$id"'","command":["echo","via http"]}}}')
case "$reply" in *'via http'*'"isError":false'*) got=ok ;; *) got="$reply" ;; esac
check "an agent can connect over HTTP with a URL and a token" "ok" "$got"
check "the API refuses a call without a token" "401" "$(curl -s -o /dev/null -w '%{http_code}' "$NULLDEVICE_URL/v1/devices")"
check "one container is running"       "1" "$(docker ps -q --filter label=nulldevice=1 | wc -l | tr -d ' ')"
second=$("$bin" create linux 120)
"$bin" destroy "$second"
check "destroy removes the container"  "1" "$(docker ps -q --filter label=nulldevice=1 | wc -l | tr -d ' ')"
cleanup
check "stopping the server leaves no device behind" "0" "$(docker ps -q --filter label=nulldevice=1 | wc -l | tr -d ' ')"

[ $fail -eq 0 ] && echo "OK: Linux device works end to end"
exit $fail
