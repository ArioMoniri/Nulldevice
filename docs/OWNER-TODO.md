# Owner to-do

Things only the owner can do. This repository is public, so this file never
holds account IDs, email addresses, keys or billing identifiers.

## Waiting on you now

### 1. Apply the tightened boundary
Why: the first boundary stopped the role from stopping, changing or
deleting other projects' machines, but not from launching untagged ones,
attaching or snapshotting their disks, adding routes in their networks, or
reading their logs. The new version closes those. It matters most once
real devices run in AWS.

What to do, as an administrator (CloudShell works):

```sh
git clone https://github.com/<owner>/<repository>.git   # or git pull
cd <repository>/docs/owner
./update-boundary.sh
```

It publishes `boundary-policy.json` as a new version of
`nulldevice-boundary` and changes nothing else. No cost. It prints the one
command that switches back to the previous version.

What it adds:
- instances, Dedicated Hosts, volumes, snapshots, images, VPCs, subnets,
  security groups, route tables, internet and NAT gateways, addresses, VPC
  endpoints and launch templates must be tagged `Project=nulldevice` in the
  same request that creates them. Volumes created by a launch count, so a
  launch must tag its volumes too;
- anything those calls build on (the subnet a machine launches into, the
  volume behind a snapshot, the route table a route goes into) must already
  carry the tag, so other projects' resources cannot be used;
- attaching, associating, and reading the console or password are allowed
  only on tagged resources;
- log reading only in log groups named `nulldevice-*`.

Checked before handing over: 23 cases in the IAM policy simulator
(`docs/evidence/05-boundary-v2-simulation.txt`). It has not been applied or
tried against live resources. Everything Nulldevice has built so far is
tagged, so nothing existing is affected. After you apply it, tell the
agent; it re-runs `scripts/verify-phase0.sh` to confirm.

Still open after this version:
- the role may still be able to launch from another project's private
  machine image (image and image-snapshot ARNs carry no account, so the
  rules cannot tell a private one from a public one);
- network interfaces created by a launch are not required to be tagged.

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
