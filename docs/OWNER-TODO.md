# Owner to-do

Things only the owner can do. This repository is public, so this file never
holds account IDs, email addresses, keys or billing identifiers.

## Waiting on you now

### 1. Publish the boundary once more (small fix)
The allow-list boundary was applied on 2026-12-12 and works: the live
policy matched the repository, and 20 of 21 checks passed. The one failure
was a mistake in the policy itself: a wildcard also refused *reading* the
inline policy of a Nulldevice role, so the drift check could not run. The
file is corrected (and now lets the role use the policy simulator, which
only reads). Publish it again the same way. Nothing got looser except
those two read-only actions.

This correction could not be dry-run: the applied boundary refuses the
simulator. The agent verifies after you publish.

What to do, as an administrator (CloudShell works):

```sh
git clone https://github.com/<owner>/<repository>.git   # or git pull
cd <repository>/docs/owner
./update-boundary.sh
```

It publishes `boundary-policy.json` as a new version of
`nulldevice-boundary` and changes nothing else. No cost. It prints the one
command that switches back to the previous version.

What the role can do afterwards:
- read: describe EC2, read IAM, budgets, quotas, prices;
- EC2: a fixed list of create actions, each of which must tag what it
  creates `Project=nulldevice` and build only on tagged resources; change
  or delete only tagged resources;
- IAM: roles, policies and instance profiles named `nulldevice-*`, every
  role carrying this boundary; never the boundary or the bootstrap role;
- S3 buckets, log groups, budgets, topics and secrets named `nulldevice-*`.

Gone entirely: KMS, creating or changing audit trails, alarms, reserved
purchases, network interfaces, snapshot copies, the shared GitHub login
provider, service-linked roles, anything not listed.

Checked before handing over: 54 cases in the IAM policy simulator
(`docs/evidence/05-boundary-v2-simulation.txt`). **It has not been applied
or tried against live resources**, so something Nulldevice needs may turn
out to be missing. After you apply it, tell the agent; it re-runs
`scripts/verify-phase0.sh` and reports anything refused.

Still open after this version:
- the role can read every IAM policy and role in the account (needed to
  manage its own);
- it can point the trust of a `nulldevice-*` role at any outside account
  or repository. Such a role is still held by the boundary, but review new
  roles;
- a launch must tag its network interface and volumes, or it is refused.

A separate AWS account remains the only exact separation.

### 2. Add services to the boundary when later phases need them
The agent asks, naming the action and why; you add them as a new version of
the boundary policy. Known already: activating cost allocation tags (step
1), and security group rules need a test before the first instance.

### 3. Rotate the `nulldevice-agent` key now and then
You chose to keep one plain access key. Every few months: IAM, Users,
`nulldevice-agent`, Security credentials, create a new key, put it in the
claude.ai cloud environment, then delete the old key.

## Done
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
