# Self-hosting: setting up your AWS account

This is how the project's own development environment was built. It has not
yet been repeated from scratch by a second person, so expect rough edges and
please report them.

What you get today (Phase 0): remote state, four budget alarms, a private
network with one NAT gateway, and a read-only role for GitHub Actions. No
devices yet; see `ROADMAP.md`.

Running cost: about 1.20 USD a day, almost all of it the NAT gateway.

Current limit: the code accepts only us-east-2, us-west-2 and us-east-1.
Other regions are planned as an input.

## 1. Choose how to isolate it

**A separate AWS account (simplest).** If Nulldevice is the only thing in
the account, you need no fence. Use an administrator identity, skip step 2,
and your bill for that account is your Nulldevice bill.

**An account you share with other projects.** Do step 2. It creates a
fence so that nothing here can read, change or delete your other resources:

| Created | What it is | What it can do |
|---|---|---|
| `nulldevice-agent` | IAM user that holds your one access key | Only enter the role below |
| `nulldevice-bootstrap` | IAM role, 1-hour sessions | Administrator inside the boundary |
| `nulldevice-boundary` | Permissions boundary | Limits the role to three regions and to resources named `nulldevice-*` or tagged `Project=nulldevice`; new machines and disks must carry the tag; no users, no keys |

## 2. Shared account only: create the fence

As an administrator of the account (AWS CloudShell works):

```sh
git clone https://github.com/<owner>/<repository>.git
cd <repository>/docs/owner
./bootstrap-setup.sh
```

Then in the console: IAM, Users, `nulldevice-agent`, Security credentials,
Create access key. The script changes nothing that already exists, and its
last lines list the commands that undo it.

When a later release changes `boundary-policy.json`, apply it the same way
with `./update-boundary.sh`. It publishes a new version of the boundary and
prints the command that switches back.

What the boundary does not cover: the role can still launch from another
project's private machine image or copy one of its existing snapshots, and
can create untagged network resources. If other projects in the account
hold data that must stay separate, use a dedicated account instead.

## 3. Tools

- AWS CLI
- OpenTofu 1.10 or newer (the pinned version is in `ci/tools.env`)

## 4. Credentials

Never commit these. Set them in your shell or your CI's secret store:

```sh
export AWS_ACCESS_KEY_ID=...            # the nulldevice-agent key
export AWS_SECRET_ACCESS_KEY=...
export NULLDEVICE_ALARM_EMAIL=you@example.com
```

Shared account: work through the role, not the key. In `~/.aws/config`:

```ini
[profile nulldevice]
role_arn = arn:aws:iam::<your account ID>:role/nulldevice-bootstrap
credential_source = Environment
region = us-east-2
```

```sh
export AWS_PROFILE=nulldevice
aws sts get-caller-identity   # should show the nulldevice-bootstrap role
```

## 5. Build it

```sh
scripts/tf.sh bootstrap        # once: creates the state bucket
scripts/tf.sh dev plan
scripts/tf.sh dev apply
scripts/verify-phase0.sh       # every line should say PASS
```

The budget amounts, network range and number of zones are variables in
`infra/dev/variables.tf`. The GitHub Actions role is tied to the repository
your `origin` remote points at; set `TF_VAR_github_repository=owner/name` to
change that.

## 6. Make the budget alarms count

The budgets only see spend tagged `Project=nulldevice`, and AWS ignores a
tag for billing until you activate it: Billing and Cost Management, Cost
allocation tags, select `Project`, Activate. It can take a day to appear in
that list and another day to take effect. In a shared account an
administrator has to do this; the fenced role cannot.

## 7. Take it down

```sh
scripts/tf.sh dev destroy
```

The state bucket refuses to be destroyed by accident. Empty and delete it
by hand when you are sure, then undo step 2 if you did it.
