# Nulldevice

<p align="center">
  <img src="assets/devices.svg" alt="Five devices: Linux, Windows, Android, iOS Simulator, macOS" width="640">
</p>

Nulldevice rents short-lived devices to AI agents. An agent asks for a
machine, uses it for a few minutes, and gives it back. One API, one MCP
server and one prepaid balance cover five platforms:

| Platform | Notes |
|---|---|
| Linux | Built first |
| Windows | |
| Android emulator | |
| iOS Simulator | Runs on Apple hardware; reserved by the day (Apple's licence) |
| macOS | Runs on Apple hardware; reserved by the day (Apple's licence) |

## Status

Early. Linux devices work on a single machine: the API, the CLI and the MCP
server drive real containers. The other platforms, balances and the hosted
service are not built yet. [ROADMAP.md](ROADMAP.md) has the order.

## Try it

Needs Docker.

```sh
export NULLDEVICE_TOKEN=$(openssl rand -hex 24)
docker compose up --build -d

export NULLDEVICE_URL=http://127.0.0.1:8080
go build -o nulldevice ./cmd/nulldevice

id=$(./nulldevice create linux 600)     # a Linux device for ten minutes
./nulldevice exec "$id" -- uname -a
./nulldevice push "$id" notes.txt /work/notes.txt
./nulldevice pull "$id" /work/notes.txt -
./nulldevice destroy "$id"
```

For an AI agent, register `nulldevice mcp` as an MCP server (stdio) with
the same two environment variables. It offers `device_create`,
`device_exec`, `device_write_file`, `device_read_file`, `device_list` and
`device_destroy`.

The HTTP API is the same thing underneath: `POST /v1/devices`,
`POST /v1/devices/{id}/exec`, `PUT` and `GET /v1/devices/{id}/files?path=`,
`DELETE /v1/devices/{id}`, all with `Authorization: Bearer <token>`.

The control plane starts devices through the Docker socket, which is root
on that machine. Run it on a machine you are willing to hand over, and keep
the port on localhost unless TLS is in front of it.

## How it will work

1. An agent calls the API or the MCP server and asks for a device.
2. A driver for that platform starts one and hands back a session.
3. The agent runs commands, moves files and reads the screen through a small
   guest agent on the device.
4. The device is destroyed when the session ends. Use is metered per minute
   against a prepaid balance.

## Self-hosting

You will be able to run Nulldevice yourself, on one machine or in your own
cloud account, with no payments provider and no dependency on the hosted
service. This is a rule for every phase, not an afterthought; the roadmap
spells out what it means. macOS and the iOS Simulator need a Mac you supply.

To prepare your own AWS account, including one you share with other
projects, see [docs/self-hosting-aws.md](docs/self-hosting-aws.md).

## What is in this repository

The public parts: guest agent, CLI, driver contract, skills and recipes.
Billing and the hosted console are private. The hosted service runs this
code, not a fork of it.

| Path | What |
|---|---|
| `cmd/nulldevice` | The one binary: control plane, CLI and MCP server |
| `driver/` | The driver contract, the Linux (Docker) driver and a fake for tests |
| `compose.yaml` | One-command self-hosting |
| `ROADMAP.md` | Phases and the rules that hold in all of them |
| `docs/DECISIONS.md` | What was decided and why |
| `docs/owner/` | The permissions boundary that fences the project inside a shared cloud account |
| `infra/` | OpenTofu code: the state bucket, budgets, a private network, the CI role |
| `scripts/tf.sh` | Runs OpenTofu with the remote state and variables filled in |
| `scripts/verify-phase0.sh` | Checks the cloud foundations exist and match the code |
| `scripts/check-*.sh` | CI checks: pinned actions, credentials, private details, dependency cooldown |
| `docs/security.md` | What a security review found, what is fixed, and the gates before strangers are let in |
| `docs/legal.md` | Licence and compliance constraints (research, not legal advice) |
| `docs/billing-polar.md` | Payments design (not built yet) |
| `assets/` | The header animation, as SVG and as Lottie |

## Security

No account IDs, keys, email addresses or billing identifiers belong in this
repository, and CI rejects them. If you find one, or any other security
problem, please open a private security advisory on GitHub rather than a
public issue.

## Licence

Apache-2.0. See [LICENSE](LICENSE).
