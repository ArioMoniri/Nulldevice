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
| iOS Simulator | Runs on Apple hardware |
| macOS | Runs on Apple hardware |

## Status

Early. Phase 0 (foundations) is in progress and there is nothing to run yet.
[ROADMAP.md](ROADMAP.md) says what comes next and in what order.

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
| `ROADMAP.md` | Phases and the rules that hold in all of them |
| `docs/DECISIONS.md` | What was decided and why |
| `docs/owner/` | The permissions boundary that fences the project inside a shared cloud account |
| `infra/` | OpenTofu code: the state bucket, budgets, a private network, the CI role |
| `scripts/tf.sh` | Runs OpenTofu with the remote state and variables filled in |
| `scripts/verify-phase0.sh` | Checks the cloud foundations exist and match the code |
| `scripts/check-*.sh` | CI checks: pinned actions, credentials, private details, dependency cooldown |
| `docs/billing-polar.md` | Payments design (not built yet) |
| `assets/` | The header animation, as SVG and as Lottie |

## Security

No account IDs, keys, email addresses or billing identifiers belong in this
repository, and CI rejects them. If you find one, or any other security
problem, please open a private security advisory on GitHub rather than a
public issue.

## Licence

Apache-2.0. See [LICENSE](LICENSE).
