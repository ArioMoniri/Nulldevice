# Owner to-do

Things only the owner can do. This repository is public, so this file never
holds account IDs, email addresses, keys or billing identifiers.

## Waiting on you now

### 1. Nothing urgent in AWS
The allow-list boundary is live (version 3, published 2026-12-12) and
verified: it matches `docs/owner/boundary-policy.json`, all 21 checks of
`scripts/verify-phase0.sh` pass under it, and live probes confirm that KMS
is refused, an untagged VPC is refused and a tagged one is allowed.

What it still allows that you should know about:
- the role can read every IAM policy and role in the account;
- it can point the trust of a `nulldevice-*` role at any outside account
  or repository (that role is still held by the boundary);
- a launch must tag its network interface and volumes, or it is refused.

A separate AWS account remains the only exact separation.

### 2. Add services to the boundary when later phases need them
The agent asks, naming the action and why; you add them as a new version of
the boundary policy. Known already: activating cost allocation tags (step
1), and security group rules need a test before the first instance.

**Asked for now: the first Windows test.** The Windows driver is written
but untested on a real machine. The session's own safety check refused
the step that would test it (2026-12-13): applying `infra/dev` with
`t3.medium` and `t3.large` added to `device_instance_types`, then running
`E2E_WINDOWS=1 scripts/e2e-ec2.sh`. Say yes and the agent runs both; cost
is one small Windows instance for about ten minutes.

**Asked for now (optional, not urgent): network flow logs.** They record
which addresses device instances talked to, which the legal drafts
mention for abuse handling. The boundary refused `ec2:CreateFlowLogs` on
the Nulldevice VPC (2026-12-12). To allow it, add `ec2:CreateFlowLogs`
and `ec2:DeleteFlowLogs` to the `Ec2` statement of
`docs/owner/boundary-policy.json` and publish it as a new version. Until
then the two statements about flow logs in `legal/` stay unconfirmed.

### 3. Rotate the `nulldevice-agent` key now and then
You chose to keep one plain access key. Every few months: IAM, Users,
`nulldevice-agent`, Security credentials, create a new key, put it in the
claude.ai cloud environment, then delete the old key.

## Done
- Allow-list boundary applied and verified (2026-12-12, version 3).
- `Project` cost allocation tag activated (2026-12-12). Budgets count spend
  from then on; AWS evaluates them a few times a day, so an alarm can lag
  by 8 to 12 hours.
- Mac host quota requests submitted (2026-12-12), cases open with AWS.
- Decided 2026-12-11: no GuardDuty, no S3 account-level public access
  block, no second CloudTrail trail, one agent key stays (see
  `DECISIONS.md`). Mac host quota requests approved for submission.
- Policy `nulldevice-boundary`, user `nulldevice-agent`, role
  `nulldevice-bootstrap` (you, 2026-12-11).
- State bucket, four budgets, the dev network and the role
  `nulldevice-github-ci` (agent, 2026-12-11; `scripts/verify-phase0.sh`).

## Optional, later
Not needed now. These replace the long-lived key with short-lived access
if you ever want that.

### Your own MFA-protected way into Nulldevice
So that you, too, work through a bounded, short-lived role instead of your
administrator login. Run as administrator (CloudShell works). Replace
`<account>` and `<your-user>`; nothing here goes into this repository.

1. Make sure your IAM user has an MFA device (IAM, Users, your user,
   Security credentials).
2. Save this as `trust.json`:
   ```json
   {
     "Version": "2012-10-17",
     "Statement": [{
       "Effect": "Allow",
       "Principal": { "AWS": "arn:aws:iam::<account>:user/<your-user>" },
       "Action": "sts:AssumeRole",
       "Condition": {
         "Bool": { "aws:MultiFactorAuthPresent": "true" },
         "NumericLessThan": { "aws:MultiFactorAuthAge": "3600" }
       }
     }]
   }
   ```
3. Create the role with the same boundary:
   ```sh
   aws iam create-role --role-name nulldevice-owner \
     --assume-role-policy-document file://trust.json \
     --permissions-boundary arn:aws:iam::<account>:policy/nulldevice-boundary \
     --max-session-duration 3600 \
     --tags Key=Project,Value=nulldevice Key=Env,Value=dev Key=Owner,Value=fleet
   aws iam attach-role-policy --role-name nulldevice-owner \
     --policy-arn arn:aws:iam::aws:policy/AdministratorAccess
   ```
4. Use it. In `~/.aws/config` on your machine:
   ```ini
   [profile nulldevice]
   role_arn = arn:aws:iam::<account>:role/nulldevice-owner
   source_profile = default
   mfa_serial = arn:aws:iam::<account>:mfa/<your-device>
   region = us-east-2
   ```
   Then `aws --profile nulldevice sts get-caller-identity` asks for your
   MFA code and should show the `nulldevice-owner` role. In the console,
   use Switch role with the role name `nulldevice-owner`.

If you use IAM Identity Center instead, a permission set with the same
boundary does the same job; tell the agent and it will write those steps.

### Retire the `nulldevice-agent` key
The key is the last long-lived credential. Retire it when both are true:
- the MFA role above works for you;
- the `ci` workflow has run green on the main branch (after the pull
  request is merged), which shows GitHub Actions needs no stored key.

Then:
1. IAM, Users, `nulldevice-agent`, Security credentials: **Deactivate** the
   access key. Wait a day; nothing should break.
2. **Delete** the key. Remove `AWS_ACCESS_KEY_ID` and
   `AWS_SECRET_ACCESS_KEY` from the claude.ai cloud environment.
3. Optional: delete the user `nulldevice-agent` and its inline policy.

After that an agent session has no AWS access of its own. For further
cloud work either run the agent's commands yourself through the MFA role, or create a new key for a single session and delete it afterwards.
The agent will not delete the key.

## Before launch: decisions and letters only you can settle
Everything is prepared; these need you, a lawyer, or the other party.

- **Legal drafts.** `legal/` holds first drafts of the terms of service,
  acceptable-use policy, privacy policy, data processing agreement, refund
  policy and security disclosure policy. `legal/README.md` lists 62
  decisions to make (for example: businesses only or consumers too, credit
  expiry, liability cap, governing law) and the statements that describe
  planned features and must be confirmed or removed before publishing.
  Have a lawyer review them.
- **Polar.** Send the message in `docs/payments-provider.md` before
  submitting the account review.
- **Apple and AWS, in writing.** You chose per-minute Macs on shared
  hosts and said you will get permission. Send the seven questions in
  `docs/legal.md` through Apple's licence contact form and keep the
  answer. The Mac driver stays switched off for customers until then.
- **Mac hosts.** You approved two. They are allocated when AWS grants
  the quota (the cases are still open); nothing for you to do unless AWS
  asks you a question on the case.
- **Legal drafts.** All but one decision is made. Left: a lawyer's read,
  an accountant's confirmation of the 10-year record period, and eight
  statements about planned features to confirm before publishing
  (`legal/README.md`).
- **Android.** Testing is capped at 5 USD a day in total (your decision).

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
