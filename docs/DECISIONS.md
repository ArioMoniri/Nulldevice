# Decisions

Newest first. Each entry: what was decided, why, and what it costs us.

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
- Infrastructure-as-code tool (Terraform/OpenTofu or CDK): decided when the
  first resource is created.
