# Owner to-do

Things only the owner can do. This repository is public, so this file never
holds account IDs, email addresses, keys or billing identifiers.

## Waiting on you now

### 1. Activate the `Project` cost allocation tag
Until this is done the four budgets count nothing and cannot alarm.
Billing and Cost Management, then Cost allocation tags, select `Project`,
Activate. The tag is already listed there as inactive. It can take up to 24
hours to take effect, and budgets only see spend from then on. The
Nulldevice role is not allowed to do this (the boundary lets it list the
tags, not change them).

What you will see afterwards: when spend tagged `Project=nulldevice` in a
calendar month passes 100, 500, 1,000 or 2,500 USD, an email from AWS
Budgets with the subject "AWS Budgets: nulldevice-monthly-<amount> has
exceeded your alert threshold". AWS evaluates budgets a few times a day, so
an alarm can lag real spend by 8 to 12 hours. No alarm could be shown
firing during setup for these two reasons.

### 2. Three account-wide decisions
Each affects or bills your other projects, so nothing was done.

**CloudTrail.** Your account already has a multi-region trail. Proposed:
do not add a second one (it would record the same events again and bill
for the copies). Say so if you want a separate `nulldevice-*` trail anyway.

**GuardDuty.** Proposed: turn it on in the three Nulldevice regions.
- Why: threat detection on the account's API activity and network logs.
- Command (you, as administrator; the role has no GuardDuty access), once
  per region for us-east-2, us-west-2 and us-east-1:
  `aws guardduty create-detector --enable --region <region>`
- Cost: 30-day free trial per region, then billed on the volume of
  **all** activity in the account in that region, not just Nulldevice.
  The console shows a cost estimate during the trial.
- Undo: `aws guardduty delete-detector --detector-id <id> --region <region>`

**S3 account-level public access block.** Proposed: turn it on only if no
other project of yours serves files from a public bucket.
- Why: no bucket in the account can be made public by mistake.
- Command (you, as administrator):
  `aws s3control put-public-access-block --account-id <your account> --public-access-block-configuration BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true`
- Cost: none. Risk: breaks any existing public bucket or website.
- Undo: `aws s3control delete-public-access-block --account-id <your account>`
- Either way, the Nulldevice state bucket blocks public access by itself.

### 3. Mac Dedicated Host quota requests
Drafted in `docs/mac-host-quota-requests.md`, not submitted. Say yes (and
the numbers you want) and the agent submits them; they cost nothing.

### 4. Your own MFA-protected way into Nulldevice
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

### 5. Retire the `nulldevice-agent` key
The key is the last long-lived credential. Retire it when both are true:
- step 4 works for you;
- the `ci` workflow has run green on the main branch (after the pull
  request is merged), which shows GitHub Actions needs no stored key.

Then:
1. IAM, Users, `nulldevice-agent`, Security credentials: **Deactivate** the
   access key. Wait a day; nothing should break.
2. **Delete** the key. Remove `AWS_ACCESS_KEY_ID` and
   `AWS_SECRET_ACCESS_KEY` from the claude.ai cloud environment.
3. Optional: delete the user `nulldevice-agent` and its inline policy.

After that an agent session has no AWS access of its own. For further
cloud work either run the agent's commands yourself through the role from
step 4, or create a new key for a single session and delete it afterwards.
The agent will not delete the key.

### 6. Add services to the boundary when later phases need them
The agent asks, naming the action and why; you add them as a new version of
the boundary policy. Known already: activating cost allocation tags (step
1), and security group rules need a test before the first instance.

## Done
- Policy `nulldevice-boundary`, user `nulldevice-agent`, role
  `nulldevice-bootstrap` (you, 2026-12-11).
- State bucket, four budgets, the dev network and the role
  `nulldevice-github-ci` (agent, 2026-12-11; `scripts/verify-phase0.sh`).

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
