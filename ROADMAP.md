# Roadmap

Later phases are an outline and will change.

## Rules that hold in every phase

**Nothing of the operator's is exposed.** The public repository contains no
cloud account IDs, email addresses, keys, hostnames or billing identifiers.
Configuration comes from variables with example files. CI blocks commits
that contain them.

**Self-hosting stays easy.** Each phase is done only when a self-hoster can
use what it adds:
- one documented command brings up the control plane and a Linux device on a
  single machine (Docker Compose);
- an infrastructure module deploys the same thing into the self-hoster's own
  cloud account, with their regions and tags as inputs;
- `docs/self-hosting-aws.md` is kept current with every phase, including how
  to fence the project inside an account shared with other work;
- payments are optional: with no payments provider configured, balances are
  off and everything else works;
- drivers follow a published contract, so a self-hoster can add or drop
  platforms;
- the hosted service runs the same public code plus private billing and
  console, never a fork.

macOS and the iOS Simulator need Apple hardware. Self-hosters bring their
own Mac; the docs will say so plainly.

## Phase 0: foundations (in progress)
- Separated cloud home with a permissions boundary, tags and three regions.
- Short-lived access; no long-lived keys in use.
- Budget alarms, audit logging, region restriction proven by a denied call.
- Infrastructure as code with remote, locked state; a minimal private network.
- Mac Dedicated Host quota requests drafted.
- CI that fails on unpinned actions, leaked secrets, private details and
  dependencies younger than the cooldown.
- Payments integration design.

## Phase 1: Linux devices (in progress)
Done: driver contract, Linux driver on Docker, HTTP API, CLI, MCP server,
one-command self-hosting with Docker Compose, tests against real containers.

Still to do:
- Linux devices isolated strongly enough for strangers (virtual machines,
  not containers) for the hosted service, and the guest agent that goes
  with them.
- Accounts and per-account tokens; today there is one shared token.
- State that survives a restart; today the control plane keeps devices in
  memory and destroys them all when it stops.
- Screen access (screenshots, input) for graphical work.
- The infrastructure module that deploys this into a self-hoster's cloud.

## Phase 2: prepaid balance
Ledger with per-minute metering, credit top-ups through the payments
provider, console. Self-hosters can leave this off.

## Phase 3: the other platforms
Windows, Android emulator, macOS and iOS Simulator, each as a driver behind
the same contract.

## Launch
All five platforms, hosted service open, self-hosting guide complete.
