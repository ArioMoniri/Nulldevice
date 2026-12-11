# Owner to-do

Things only the owner can do. This repository is public, so this file never
holds account IDs, email addresses, keys or billing identifiers.

## Waiting on you now

### 1. Separate Nulldevice inside your existing AWS account
Nothing that exists today is changed. Three new things are created.

1. Sign in to the AWS console as an administrator and open CloudShell.
2. Get `docs/owner/` into CloudShell (upload the four files, or clone this
   repository there) and run `./bootstrap-setup.sh`.
3. IAM → Users → `nulldevice-agent` → Security credentials → Create access
   key (use case "Command Line Interface").
4. On claude.ai, create a **new** cloud environment for this repository
   (do not reuse "Default", which carries another project's keys). Give it
   `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` and
   `AWS_DEFAULT_REGION=us-east-2`. Start a new session on it.

What each identity can do:

| Identity | Type | Access |
|---|---|---|
| `nulldevice-agent` | user, holds the one access key | Only `sts:AssumeRole` into `nulldevice-bootstrap`. Nothing else. |
| `nulldevice-bootstrap` | role, 1-hour sessions | Administrator, cut down by `nulldevice-boundary`. |
| `nulldevice-boundary` | permissions boundary | See below. Only you can edit or remove it. |

The boundary allows EC2, S3, KMS, CloudWatch and Logs, SNS, Secrets Manager,
CloudTrail, Budgets, Service Quotas, tagging and IAM, and then denies:
- every region except us-east-2, us-west-2 and us-east-1;
- IAM changes on anything not named `nulldevice-*`, including all users and
  access keys;
- creating a role that does not carry the same boundary;
- S3 buckets, secrets, topics, log groups, trails and budgets not named
  `nulldevice-*`;
- stopping, changing or deleting EC2 resources and KMS keys not tagged
  `Project=nulldevice`.

Later phases need more services. The agent will ask; you add them as a new
version of the boundary policy.

### 2. Decisions the role is deliberately not able to make
These affect the whole account, not just Nulldevice, so they are yours:
- GuardDuty (per-account, billed on all activity in the account).
- S3 account-level public access block (would also apply to other projects'
  buckets).
- A CloudTrail trail (the role can create one named `nulldevice-*`, but it
  records the whole account; the agent asks first).

### 3. After the first Nulldevice resource exists
- Billing → Cost allocation tags → activate `Project` (can take 24 hours to
  appear, and another 24 to take effect). The agent can do this if you prefer.

### 4. Retire the bootstrap key
Once the agent reports that short-lived access works (GitHub Actions through
OIDC, you through a role that requires MFA): IAM → Users → `nulldevice-agent`
→ deactivate, then delete, the access key. The agent will not delete it.

## Polar (needed before live payments)
- [ ] Identity verification
- [ ] Payout account
- [ ] Product website
- [ ] Support email
- [ ] Submit the account review (after the four above; tell the agent first)

## Details kept out of this repository
The account ID, the alarm email address and Polar identifiers are known to
the agent from the session and will live in the private `nulldevice-cloud`
repository once it has a remote.
