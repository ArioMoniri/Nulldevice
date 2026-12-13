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
server drive real containers, with separate accounts and optional
pay-per-minute balances. The other platforms, the payments link and the
hosted service are not built yet. [ROADMAP.md](ROADMAP.md) has the order.

It is safe for running your own agents on your own machine. It is not yet
safe to rent to strangers; [docs/security.md](docs/security.md) says why.

## Try it

Needs Docker with Compose. Nothing else: the CLI runs inside the container.

```sh
export NULLDEVICE_TOKEN=$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')
docker compose up --build -d

nd() { docker compose exec -e NULLDEVICE_TOKEN nulldevice nulldevice "$@"; }

id=$(nd create linux 600)               # a Linux device for ten minutes
nd exec "$id" -- uname -a
nd exec "$id" -- sh -c 'echo hello > /work.txt'
nd pull "$id" /work.txt -
nd extend "$id" 300                     # five more minutes
nd destroy "$id"
```

Before letting anyone else use it, run `sudo scripts/device-firewall.sh`
on the machine (after each boot): it keeps devices away from the host and
its private network. See `docs/security.md`.

To use the CLI from your own shell instead, build it (Go 1.24):
`go build -o nulldevice ./cmd/nulldevice`. It talks to
`http://127.0.0.1:8080` unless `NULLDEVICE_URL` says otherwise.

**For an AI agent**, there are three ways in; see `docs/connect.md`:
MCP over HTTP (a URL and a token, nothing to install: `POST /mcp`), MCP
over stdio (`nulldevice mcp` with `NULLDEVICE_TOKEN`, and `NULLDEVICE_URL`
if needed), or the plain HTTP API. Tools:
`device_create`, `device_exec` (with working directory, environment and a
background mode for servers), `device_write_file`, `device_read_file`,
`device_list_dir`, `device_list`, `device_extend`, `account`,
`device_destroy`. Binary files go in and out as base64.

**The HTTP API** is the same thing underneath, with
`Authorization: Bearer <token>`. `openapi.yaml` describes every call;
`GET /v1/account/usage` shows what you were charged and given back.

| Call | What |
|---|---|
| `POST /v1/devices` | Start a device. Send `Idempotency-Key` to make retries safe |
| `GET /v1/devices`, `GET /v1/devices/{id}` | Your devices |
| `POST /v1/devices/{id}/exec` | Run a command |
| `PUT`, `GET /v1/devices/{id}/files?path=` | Move a file in or out |
| `POST /v1/devices/{id}/extend` | Add time |
| `DELETE /v1/devices/{id}` | Destroy |
| `GET /v1/account` | Balance, limits, prices |

**Several users.** Set `NULLDEVICE_ADMIN_TOKEN` as well (or instead), then:

```sh
nda() { docker compose exec -e NULLDEVICE_ADMIN_TOKEN nulldevice nulldevice admin "$@"; }
nda account-create alice 2              # prints alice's token once
nda credit <account id> 5000 order-1    # only if you set a price
nda disable <account id>                # stops the customer and their devices
```

Each account sees only its own devices. Charging is off unless you set
`NULLDEVICE_PRICE_LINUX` (credit units per minute).

**Your data** (accounts, the ledger, the audit log) is in the
`nulldevice-data` volume. Back that volume up; to upgrade, pull the new
code and run `docker compose up --build -d` again. Devices do not survive
a restart; what was paid for and not used is refunded.

**Know this before you run it.** The control plane starts devices through
the Docker socket, which is root on that machine. Run it on a machine you
are willing to hand over, and keep the port on localhost unless TLS is in
front of it.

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

Everything needed to run it yourself: the control plane, CLI, MCP server,
driver contract, accounts and the ledger. The hosted service's console and
its payments link will be private. The hosted service runs this code, not
a fork of it.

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
| `docs/android.md` | How Android devices can run on ordinary instances |
| `docs/vm-driver.md` | Devices as whole machines: the guest agent, the driver, and the EC2 plan |
| `docs/prior-art.md` | How comparable services solve the same problems, and what to adopt |
| `legal/` | First drafts of the terms, policies and data agreement, for a lawyer to review; none is in force |
| `docs/legal.md` | Licence and compliance constraints (research, not legal advice) |
| `docs/payments-provider.md` | Which payments provider fits, and the question to ask it first |
| `docs/billing-polar.md` | Payments design (not built yet) |
| `assets/` | The header animation, as SVG and as Lottie |

## Security

No account IDs, keys, email addresses or billing identifiers belong in this
repository, and CI rejects them. If you find one, or any other security
problem, please open a private security advisory on GitHub rather than a
public issue.

## Licence

Apache-2.0. See [LICENSE](LICENSE).
