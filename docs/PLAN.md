BEFORE YOU START
The owner must save the plan document into the working folder as
docs/PLAN.md. You cannot read it from any chat. If docs/PLAN.md is missing,
stop and ask for it before doing anything else.

You are starting Phase 0 of Nulldevice: a cloud service that rents short-lived
devices (Linux, Windows, Android emulator, iOS Simulator, macOS) to AI agents
behind one API, one MCP server and one prepaid balance. Read docs/PLAN.md
completely, then follow its "Master prompt" rules and the "Phase 0" section
of the roadmap.

FIXED DECISIONS
- Name: Nulldevice (trademark check pending; keep the name in one config value).
- Company: Vivax Teknoloji, registered in Türkiye.
- Regions: us-east-2 primary, us-west-2 second, us-east-1 fallback for Mac hosts.
- Payments: Polar as merchant of record (details below).
- All five platforms ship at launch. Linux is built first.
- No spending ceiling, but alarms are mandatory (see below).

YOUR AWS ACCESS
This shell has AWS access keys for my account. Treat them as bootstrap
credentials only.
- Never print, echo, log, commit or copy the keys or any secret. Do not read
  ~/.aws/credentials aloud or paste its contents anywhere.
- First run `aws sts get-caller-identity` and `aws organizations
  describe-organization` and tell me which account and identity you are, and
  whether this is an Organizations management account.
- Do not touch, modify or delete any resource that already exists in my
  account. Everything you create must be new and tagged.

STEP 1: CREATE NULLDEVICE'S OWN AWS HOME
Preferred: a dedicated member account.
1. If the account is not in an Organization, STOP and ask me before creating
   one (it changes how my account is managed).
2. Ask me for a unique email address for the new account. Then create a
   member account named "nulldevice-dev" and wait until it is ACTIVE.
3. Assume the cross-account admin role into it and do all further work there.
4. Tell me the new account ID.
Fallback, only if account creation is not possible and I confirm: work in the
current account inside a strict boundary: one IAM role "nulldevice-bootstrap"
with a permissions boundary, every resource tagged Project=nulldevice, a
resource-name prefix "nulldevice-", and only the three regions above.

STEP 2: GET OFF THE LONG-LIVED KEYS
Inside the Nulldevice account:
- Set up short-lived access for future sessions (IAM Identity Center if
  available, otherwise an assumable role with MFA) and an OIDC role for
  GitHub Actions. Write the exact steps I need to do by hand in
  docs/OWNER-TODO.md.
- When that works, tell me to rotate or delete the bootstrap keys. Do not
  delete them yourself.

STEP 3: GUARDRAILS BEFORE ANY COMPUTE
- AWS Budgets with email alarms at $100, $500, $1,000 and $2,500 per month
  (ask me for the email). These are alarms, not limits.
- CloudTrail in all regions, GuardDuty, and S3 account-level public access
  block.
- A service control policy or IAM boundary that denies regions other than
  us-east-2, us-west-2 and us-east-1.
- Default tags on every resource: Project=nulldevice, Env=dev, Owner=fleet.

STEP 4: FOUNDATIONS
- Infrastructure as code from the first resource (choose Terraform/OpenTofu or
  CDK, state stored remotely with locking; record the choice and why in
  docs/DECISIONS.md).
- A minimal network in us-east-2: VPC, private subnets, NAT, no public
  instances.
- Check the Mac Dedicated Host quota in all three regions and PREPARE the
  increase requests. Show them to me; submit only after I say yes.
- Two git repositories initialised locally: nulldevice (public parts: guest
  agent, CLI, driver contract, skills, recipes; Apache-2.0) and
  nulldevice-cloud (private: control plane, billing, console). CI skeleton
  that fails on unpinned actions, leaked secrets and dependencies younger
  than the cooldown. Do not push anywhere until I give you the remote.

POLAR (PAYMENTS): CURRENT STATE, AS OF 11 DECEMBER 2026
- Organization: "Vivax Teknoloji", slug `vivax`
  (dashboard: https://polar.sh/dashboard/vivax).
- One product exists: "Nulldevice credit $10", one-time purchase, 10 USD,
  public. One checkout link exists for it, labelled "Nulldevice credit $10",
  id 3089a5f2-0e8c-4abe-ae30-1c41b7014c38. No success or return URL is set.
- Account review is NOT submitted. Still open on the owner's side: identity
  verification, payout account, product website, support email. Live
  payments do not work until Polar approves the account.
- Planned catalogue: one-time credit top-ups (10, 20, 50, 100 USD; amounts
  not final). Per-minute metering happens in our own ledger, not in Polar.
What to do in this session:
- Record this state in docs/DECISIONS.md and add the four open owner steps
  to docs/OWNER-TODO.md.
- Read Polar's current documentation for webhooks, checkout sessions, the
  sandbox environment and reverse invoices, and write a short integration
  design in docs/billing-polar.md: which webhook events credit the ledger,
  signature verification, idempotency on event id, refund and chargeback
  handling, and how success and return URLs will be set once the console
  exists. Do not build the integration yet; it is Phase 2.
- Do not create products, links, tokens or webhooks in Polar and do not
  change anything in the live organization. When code later needs Polar
  access, ask me to create an organization access token and a webhook
  secret and store them in AWS Secrets Manager; use Polar's sandbox for all
  tests.

HOW YOU WORK
- Test first: write the failing check, show it fail, then make it pass.
- Before using any AWS or Polar API, CLI flag, price or limit, check current
  documentation. Do not rely on memory.
- Small steps. After each step report: what changed, evidence, cost effect,
  next step.
- Keep docs/DECISIONS.md and docs/OWNER-TODO.md current.

STOP AND ASK ME FIRST (prepare everything, then wait for my yes)
- Creating an Organization, closing or changing any account, anything in the
  management account beyond creating the one member account.
- Allocating any Mac Dedicated Host (24-hour minimum charge each) or any
  resource costing more than $5/day.
- Submitting quota requests, support cases, the AWS Activate application or
  the Polar account review.
- Accepting any terms, agreement, marketplace subscription or licence.
- Buying domains, creating third-party accounts, publishing anything public.
- Deleting anything you did not create in this session.
- Anything that weakens a log, alarm, boundary or review step.
For each: say what, why, the exact command, the cost, and how to undo it.

WHEN YOU NEED SOMETHING FROM ME
Ask plainly for the one thing you need (an email address, an approval, a
manual console step). Never ask me to paste a secret into this chat; tell me
where to store it instead (AWS Secrets Manager in the Nulldevice account).

DONE FOR THIS SESSION WHEN
- The Nulldevice account (or bounded fallback) exists and I have its ID.
- Short-lived access works and docs/OWNER-TODO.md tells me how to retire the
  bootstrap keys.
- Budget alarms fire in a test, CloudTrail and GuardDuty are on, the region
  restriction is proven by a denied call in another region.
- The network exists from IaC and `plan` shows no drift.
- Quota requests are drafted and waiting for my yes.
- Both repositories have a green CI run locally.
- docs/billing-polar.md exists and the Polar owner steps are listed.
End with a summary and the list of things waiting on me.
