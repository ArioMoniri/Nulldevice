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

Also done: the guest agent and the driver for whole-machine devices
(`docs/vm-driver.md`), accounts, extend, background commands.

Still to do:
- The EC2 provisioner that supplies a machine per device, and the control
  plane running inside the network.
- Device state that survives a restart; today devices are destroyed when
  the control plane stops.
- Screen access (screenshots, input) for graphical work.
- The infrastructure module that deploys this into a self-hoster's cloud.

## Phase 2: prepaid balance (in progress)
Done: accounts with their own tokens and limits, strict separation between
customers, an operator API, an append-only ledger with pay-up-front
metering by the minute, an audit log. All optional: with no price set,
nothing is charged.

Still to do: the payments webhook that turns a purchase into credit
(`docs/billing-polar.md`), the console, request-rate limits, the legal
documents listed in `docs/legal.md`.

## Phase 3: the other platforms
Each as a driver behind the same contract, one customer per machine:
- Windows: Windows Server instances with the licence included.
- Android: Cuttlefish, the open-source Android virtual device, on an
  ordinary instance with nested virtualisation (`docs/android.md`).
- macOS and iOS Simulator, two ways: a whole Mac leased to one customer
  for at least 24 hours and charged by use; or a Mac the customer brings
  (their own machine or their own cloud account) that Nulldevice only
  drives. Both fit Apple's licence on a plain reading (`docs/legal.md`).
  Bring-your-own needs no host spending by us and can be built first.

## Launch
All five platforms, hosted service open, self-hosting guide complete.
