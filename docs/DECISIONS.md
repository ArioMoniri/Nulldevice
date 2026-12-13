# Decisions

Newest first. Each entry: what was decided, why, and what it costs us.

## 2026-12-12: Owner decisions on terms, and the Mac model
The owner approved these for the legal documents:
1. Customers are businesses and developers only, no consumers.
2. Minimum age 18.
3. Credit expires 12 months after the last purchase.
4. Unused paid credit is refundable on request and at account closure;
   promotional credit is not.
5. A negative balance (after a chargeback) blocks use until settled; it is
   not pursued as a debt.
6. Liability cap: what the customer paid in the last 12 months.
7. Governing law and courts: Türkiye, Istanbul (a lawyer should confirm
   this suits foreign customers).
8. Logs are kept 90 days.
9. Customers are told of a breach within 72 hours.
10. Sanctioned countries are blocked; the list is published.
11. Attacks, spam and mining: suspended at once without notice; the
    account is closed on a repeat.
12. Security reports: GitHub private advisories plus an email address; no
    paid rewards.
13. Customers are not charged for time the service itself was down.
    Implemented the same day: the server records every few seconds that
    it is alive, and after a crash devices are charged only up to that
    moment.

Mac: the owner chose per-minute Macs and Simulators on shared hosts
(structures 4 and 5 in `legal.md`), with clean isolation between
customers, and takes on getting written permission from Apple and AWS.
On our reading Apple's licence does not allow this without that
permission, so the Mac driver is built for it but not offered to
customers until the permission is in hand. Isolation rules stay: one
customer on a Mac at a time, and a full wipe before the next. No Mac host
is allocated until the owner says yes to the cost (about 30 USD a day
each).

## 2026-12-12: Second round of owner decisions
- The 36 remaining defaults for the legal documents are accepted as
  proposed, with two changes: Macs are offered to customers before Apple
  confirms in writing, and Mac pricing is per minute with no minimum.
  Our reading stays that Apple's licence does not allow this without
  written permission; the owner accepts that risk and is seeking the
  permission.
- No data protection officer; no cross-border transfer clauses; no
  separate Turkish or US state privacy sections; Istanbul courts for all
  customers. Ledger and tax records are kept 10 years (the longer of the
  Turkish tax and commercial-code periods, as we understand them; an
  accountant should confirm).
- Two Mac hosts are approved (about 60 USD a day together, 24-hour
  minimum each). They are allocated once AWS grants the quota, which is
  still under review.

## 2026-12-12: Guards against a runaway bill
Outside the service: four daily AWS budget alarms (25, 75, 150, 300 USD a
day) next to the monthly ones. They lag by hours. Inside the service,
which acts at once: a hard limit on devices, a device limit per account,
per-account limits on request rate and open requests, and a cap on what
one account may spend in 24 hours (default 100 USD, settable). Customers
pay before they use, so the remaining exposure is fraud on the payment
side and our own bugs.

## 2026-12-12: MCP over HTTP
The control plane serves MCP at `/mcp`: one message per POST, one JSON
answer, the account token as bearer token. No stream and no session, so
it works with any harness and behind any proxy. Its tools call the API on
the loopback address with the caller's token, so no rule is duplicated.
See `connect.md`.

## 2026-12-12: The MCP server speaks both protocol revisions
It answers the 2025-11-25 handshake and the 2026-07-28 form without a
handshake (`server/discover`, a version named on each request; an unknown
version is refused). Tools carry hints (read-only, destructive), creating
and extending a device return a structured result, and a client can
cancel a running call. Checked against the published specification text,
not against a 2026-07-28 client: none was at hand.

## 2026-12-12: Linux devices as EC2 instances work end to end
See `vm-driver.md`. Added for it: an artifacts bucket, a control-plane
role and security group, and one rule letting the control plane reach
device agents. None of it has a running cost. The control-plane role can
launch and remove instances but cannot give a device a role.

## 2026-12-12: Owner decisions on budget, payments and pull requests
- Android testing may spend at most 5 USD a day in total.
- Payments: the owner reports that Polar is fine with the business. Get
  that in writing before launch if it is not already.
- Work may be split into separate pull requests from now on.

## 2026-12-12: Device instances: one shared security group, limited outbound
All device instances share one security group. That is enough to keep
customers apart, because a security group lets nothing in unless a rule
allows it and no rule lets devices reach each other; a group per device
would add calls and clean-up for no gain. Outbound is limited to web, DNS
and time, which blocks mail and arbitrary ports from the start. Cost:
software that needs other ports (for example git over SSH) will not work
until an allow-list per customer exists. The first real launch under the
allow-list boundary worked without any boundary change.

## 2026-12-12: Android runs on ordinary instances after all
AWS now offers nested virtualisation on recent Intel instance families at
no extra charge, so an Android virtual device no longer needs a
bare-metal host. The first Android driver will be Cuttlefish, the Android
project's own open-source virtual device, on an instance of 2 to 4 USD a
day, one customer per instance, driven through the guest agent. redroid
(Android in a container on Arm) is the fallback. Google's SDK emulator
and Google's system images are left out until a lawyer has read their
licence. Nothing is tested yet. See `docs/android.md`.

## 2026-12-12: Macs: lease for a day, charge by use; or bring your own
A second legal review ranked the ways to offer macOS and the iOS
Simulator. Two fit Apple's licence on a plain reading and are what we
build: a whole Mac leased to one customer for at least 24 hours, which we
may still *price* by the minute of use (the licence regulates the lease,
not the price; we carry the idle hours), and a Mac the customer supplies
themselves, on their desk or in their own cloud account, which our
software only drives. The Simulator runs inside the customer's own leased
Mac, never on a Mac shared with others. Job-only services and
simulator-only APIs on shared Macs, which others offer, rest on practice
and not on any Apple text; we add them only with Apple's written yes. The
questions for Apple are in `docs/legal.md`. Cost of the first model: a
host is about 30 USD a day whether or not it is used, so pricing must
cover idle time.

## 2026-12-12: Payments: ask Polar first, Creem as fallback
Polar supports Türkiye, has prepaid credit built in and already serves a
comparable business, but lists "VPN, VPS & VDS services" as restricted and
has a prohibited line about "balances for customers". The owner sends the
message in `docs/payments-provider.md` before submitting the account
review. Creem is the fallback: it allows closed-loop prepaid balances in
writing. Top-ups should start at 20 USD because of the fixed fee.

## 2026-12-12: Machine devices are a guest agent plus a provisioner
The hosted service gives every device its own machine. That is built in
two halves. A guest agent runs inside the machine and carries out
commands and file transfers; a driver talks to it. Where the machine comes
from is a separate, small piece per platform (a provisioner). The agent
and the driver are done and tested, and build for Linux, Windows and
macOS. The first provisioner, EC2 instances for Linux, is designed in
`docs/vm-driver.md`. We start with one EC2 instance per device rather than
Firecracker microVMs: it needs no special hosts, fits the boundary and the
cost limit, and gives the isolation that matters. It is slower to start
and dearer per device; microVMs restored from snapshots come later.

## 2026-12-12: Third review round, and what agents were missing
A third security pass tried to break the earlier fixes and could not get
across accounts or get free usage. It found disk-fault and overload gaps,
now fixed: a failed ledger write is taken back out, a line written twice
counts once, a ledger naming an unknown account refuses to load, the audit
log rotates, downloads are spooled to disk, a panicking driver no longer
leaks capacity, and tokens set by hand must be at least 24 characters.
Still open: a refund that cannot be written is kept only in memory, and
there is no per-account cap on requests in flight.

An improvements review asked what agents and self-hosters lacked. Added:
working directory and environment for commands, a background mode for
servers, extending a device, an account tool, safe retries of create with
`Idempotency-Key`, a clear "expired" answer, and tool calls that run side
by side. Each installation now labels its own devices, so two control
planes on one machine (or the test suite) never remove each other's.
Shutdown destroys devices first. The README's quick start now needs only
Docker. `docs/prior-art.md` records how comparable services solve the same
problems and which of their practices we adopt.

## 2026-12-12: Second review round on accounts and billing
A code review of the accounts work found and reproduced: refunds lost on a
crash, a half-written ledger line swallowing the next entry, devices
handed to an account disabled a moment earlier or started during shutdown,
balance overflow, and a customer account named "default" taken over by the
environment token. All fixed with tests. The ledger now refuses to load if
a line in the middle is damaged, rather than guess a balance, and only one
server may use a data directory at a time.

## 2026-12-12: One machine serves one customer at a time, on every platform
The owner's rule: two customers are never on the same Linux, Windows,
Android or Mac machine at the same time. A hosted device is its own
virtual machine or its own physical host; a machine goes to the next
customer only after it has been destroyed or wiped. The driver contract
now carries the customer (`Spec.Tenant`) so a driver can enforce it. The
Docker driver puts devices of one installation on one machine and is
therefore for self-hosting only. This replaces the earlier idea of two
customers' virtual machines sharing one Mac.

## 2026-12-12: macOS and iOS Simulator are sold by the reserved day, not the minute
Apple's macOS licence allows leasing a Mac to a third party only for at
least 24 consecutive hours, with that customer in sole control, for
development, build and test work, after notifying Apple. So a customer
reserves one whole Mac for a day or more and runs as many sessions as they
like inside it. Per-minute macOS rental to changing customers is off the
table unless Apple agrees in writing. Details and open questions are in
`docs/legal.md`. This is research, not legal advice.

## 2026-12-12: Windows is Windows Server, Android is AOSP
Desktop Windows cannot be rented to third parties on AWS; the compliant
route is Windows Server instances with the licence included, one customer
per instance, agent access over SSH or our own agent, not Remote Desktop.
Android devices use AOSP images without Google's apps.

## 2026-12-12: Accounts, a ledger and an audit log, in plain files
Each customer has an account with its own token (only the hash is stored),
its own device limit, and sees only its own devices; someone else's device
answers like one that does not exist. An operator token, separate from
customer tokens, creates accounts, adds credit and can disable a customer,
which destroys their devices at once. Charging is optional: with no price
set, everything is free and balances are unused, so self-hosting needs no
payments. With a price, the whole lifetime is paid when a device starts
and unused whole minutes come back when it ends, so a balance cannot go
below zero. The ledger only ever grows, and the same event recorded twice
counts once, which is what the payments webhook needs later. If the
control plane crashes, devices that died with it are refunded at the next
start for the minutes after the restart; the time the server was down is
charged, because it cannot know when they really stopped. Accounts, ledger and audit log are files
in one directory: no database to run. The audit log records the program
name of each command, not its arguments, because arguments carry secrets.

## 2026-12-12: Security review, and gates before strangers
An independent review found twelve problems in the Linux code and set out
what multi-customer use needs. Seven were fixed with tests (leaked
containers, unbounded downloads, misleading error text, weak container
limits, among others). The rest need accounts and virtual machines and are
gates on opening the hosted service. On shared Macs each session gets its
own fresh virtual machine; the customer never gets the Mac itself, because
AWS's scrub between tenants takes hours. Everything is in
`docs/security.md`.

## 2026-12-12: The boundary is an allow-list (applied, version 3)
Two reviews of the boundary found the same weakness: it allowed whole
services and then denied dangerous actions by name, and names were missed
(replacing another project's root volume, tagging its encryption keys,
buying reservations, creating audit trails, reading logs by export). A
block-list cannot keep up with a service that has hundreds of actions. The
boundary now allows only what Nulldevice uses and refuses the rest by
default; the tag rules stay on top. KMS, alarms, new audit trails and the
shared GitHub login provider are no longer reachable at all. Cost: each
new need (for example a new EC2 action for a driver) is a boundary change
the owner must apply. Tested in the policy simulator (54 cases), then applied by the owner and
verified live: all checks pass, and one mistake (a rule that also blocked
reading role policies) was found by that live run and fixed in version 3. A dedicated account remains the only
exact separation.

## 2026-12-12: Linux devices are containers for self-hosting, not for strangers
The first Linux driver runs each device as a Docker container with memory,
CPU and process limits. That is right for a self-hoster running their own
agents on their own machine. It is not enough isolation to rent to
strangers: containers share the host kernel, and the control plane needs
the Docker socket. The hosted service will need a virtual-machine driver
behind the same contract before it opens. Until then the Docker driver must
not be exposed to untrusted users. Devices on the default Docker network
can also reach the host's network, so on a cloud machine set
`NULLDEVICE_DEVICE_NETWORK` to an isolated network.

## 2026-12-12: One Go binary, standard library only
The control plane, CLI and MCP server are one Go binary with no third-party
modules: a single static file is easy to self-host and to drop onto a
device later as the guest agent, and no dependencies means nothing for the
cooldown check to chase. The Linux driver shells out to the `docker` CLI
instead of importing Docker's client library for the same reason. Cost:
some things are written by hand (JSON-RPC for MCP, the HTTP client).

## 2026-12-12: Deliberately simple for now
One shared bearer token, device state in memory, all devices destroyed when
the control plane stops (so nothing is left running by accident). Accounts,
durable state and metering come with Phase 2. The base images in the
Dockerfile are pinned by digest, but the cooldown check does not look at
image digests yet.

## 2026-12-11: One access key for the agent stays, for now
The owner wants one plain access key, as in their other projects, instead
of an MFA role and key retirement. So the single key of user
`nulldevice-agent` stays in use. It can only assume `nulldevice-bootstrap`,
which gives 1-hour sessions fenced by `nulldevice-boundary`. Nothing in IAM
was changed for this. Trade-off: a long-lived key can leak and keeps
working until someone deletes it; the boundary limits what it reaches, not
whether it works. Rotate it periodically (create a new key, swap it in the
cloud environment, delete the old one). The MFA role and key retirement
remain documented as optional in `OWNER-TODO.md`. GitHub Actions still uses
no stored key.

## 2026-12-11: GuardDuty declined
The owner said no. It would bill on all activity in the shared account,
not just Nulldevice. Cost: no managed threat detection; revisit if
Nulldevice moves to its own account.

## 2026-12-11: S3 account-level public access block declined
The owner keeps public buckets in other projects, and the account-level
block would break them. Every Nulldevice bucket carries its own
bucket-level block instead (the state bucket does; later buckets must).

## 2026-12-11: Dependency cooldown of 14 days
CI rejects a pinned GitHub Action, OpenTofu provider or tool released less
than 14 days ago (`scripts/check-cooldown.sh`, value in `ci/tools.env`). A
release date that cannot be found counts as a failure. Cost: security fixes
arrive up to two weeks late unless someone overrides the cooldown on
purpose in a reviewed change.

## 2026-12-11: Budgets are four tag-filtered monthly budgets
`nulldevice-monthly-100`, `-500`, `-1000` and `-2500`, each emailing when
actual spend tagged `Project=nulldevice` passes its amount. Four budgets
instead of one with four thresholds, so the email subject says which line
was crossed. They are alarms, not limits. They count nothing until the
owner activates `Project` as a cost allocation tag (the role is not allowed
to), and they miss untagged spend such as data transfer that cannot be
tagged.

## 2026-12-11: Network is one VPC with one NAT gateway
`10.64.0.0/16` in us-east-2: two private subnets in two zones, and one
small subnet that holds only the NAT gateway. No subnet hands out public
addresses. One NAT gateway instead of one per zone: if its zone fails,
outbound internet stops for the other zone too. Accepted for dev; revisit
before launch. Price on 2026-12-11 from the AWS Price List API: 0.045 USD
per hour for the gateway plus 0.005 USD per hour for its public IPv4
address, about 1.20 USD a day (36.50 a month), plus 0.045 USD per GB
processed. No security groups yet: the boundary only lets the role change
tagged EC2 resources, and that needs a test with security group rules
before the first instance.

## 2026-12-11: CI gets a read-only role, applying stays manual
`nulldevice-github-ci` can be assumed only by GitHub Actions running on the
main branch of this repository, through the account's existing GitHub OIDC
provider (looked up, never created or changed). It carries
`nulldevice-boundary` and can only read: enough to run `plan` and detect
drift. Pull requests, including those from forks, get no cloud access.

## 2026-12-11: OpenTofu, with state in S3 and S3-native locking
Chosen over CDK: plain declarative files that a self-hoster can read and
run against their own account, no build step, and `plan` gives an exact
no-drift check. OpenTofu over Terraform for the open licence, which matters
for a public project others will run. Provider `hashicorp/aws` pinned to an
exact version with a committed lock file.

State lives in an S3 bucket named `nulldevice-tfstate-<random>` in
us-east-2: versioned, encrypted, public access blocked, TLS only. Locking
uses S3 conditional writes (`use_lockfile`), so no DynamoDB table (which
the boundary does not allow anyway). The bucket name is not committed:
`scripts/tf.sh` finds the bucket by its tags and passes it at init time.
The alarm email and repository name are passed as variables the same way.
Two roots: `infra/state` (the bucket itself) and `infra/dev`.

## 2026-12-11: The live boundary is stricter than first drafted
The owner tightened `nulldevice-boundary` after the first draft.
`docs/owner/boundary-policy.json` now matches the live policy (read back
from AWS, account ID replaced by a placeholder). Differences that matter:
- no IAM users, access keys or login profiles, and no role chaining;
- `Project` and `Owner` tags on EC2 resources can be set only when the
  resource is created, never changed afterwards;
- CloudWatch is limited to reading, metric data and alarms named
  `nulldevice-*`;
- cost allocation tags can be listed but not activated.

## 2026-12-11: No second CloudTrail trail
The account already has a multi-region trail. A second trail would record
the same management events again and be billed for the copies. Nulldevice
relies on the existing trail. The owner was shown this proposal and did not
ask for a separate trail.

## 2026-12-11: Nothing of the operator's goes in the public repository
No AWS account IDs, email addresses, keys, hostnames or billing identifiers.
Policies and infrastructure code use placeholders and variables.
`scripts/check-no-private.sh` fails the build if one slips in.

## 2026-12-11: Self-hosting is a first-class goal
Anyone should be able to run Nulldevice on their own machines or cloud
account without the hosted service and without a payments provider. See
`ROADMAP.md`.

## 2026-12-11: One AWS account, separated by boundary and tags
The owner's account is not in an AWS Organization and the owner does not want
its structure changed, so there is no dedicated member account. Nulldevice
lives in the existing account behind:
- a role `nulldevice-bootstrap` limited by the permissions boundary
  `nulldevice-boundary` (see `docs/owner/`);
- the name prefix `nulldevice-` and tags `Project=nulldevice`, `Env=dev`,
  `Owner=fleet` on every resource;
- three regions only: us-east-2 (primary), us-west-2, us-east-1 (Mac host
  fallback).

Trade-offs accepted:
- Spend is tracked by the `Project` cost allocation tag and tag-filtered
  budgets. That misses anything untagged or untaggable. A separate account is
  the only exact split; this can be revisited.
- The region limit is an IAM boundary on Nulldevice roles, not an
  organization policy. It does not bind the account's other administrators.
- Account-wide controls (GuardDuty, S3 account public access block) are the
  owner's call because they touch other projects.

## 2026-12-11: Payments through Polar as merchant of record
State today: one organization, one public one-time product (10 USD credit)
with one checkout link and no success or return URL. The account review has
not been submitted; live payments do not work until Polar approves it.
Planned catalogue: one-time credit top-ups (10, 20, 50, 100 USD, not final).
Per-minute metering happens in our own ledger, not in Polar. Integration is
Phase 2 and is tested only against Polar's sandbox.

## 2026-12-11: Fixed at the start
- Name: Nulldevice (trademark check pending; the name lives in one config
  value).
- All five platforms ship at launch: Linux, Windows, Android emulator, iOS
  Simulator, macOS. Linux is built first.
- No spending ceiling; budget alarms at 100, 500, 1,000 and 2,500 USD a month.

## Open
- Mac Dedicated Host quota requests are with AWS, awaiting approval.
