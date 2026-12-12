# Legal drafts

> **Draft for legal review. Not in force. Not legal advice.**

## What these files are

First drafts of the customer-facing documents for the **hosted**
Nulldevice service, written in plain English from the project's own
notes (`docs/legal.md`, `docs/security.md`, `docs/billing-polar.md`,
`docs/DECISIONS.md`). They exist so that a lawyer starts from text that
matches the product instead of from a blank page.

| File | What |
|---|---|
| `terms-of-service.md` | The contract: service, tokens, agents, credit, ephemeral devices, third-party and Apple software, liability |
| `acceptable-use-policy.md` | What is forbidden on devices, what we monitor, enforcement, abuse reports |
| `privacy-policy.md` | Our handling of account, billing and security-log data |
| `data-processing-agreement.md` | GDPR Article 28 terms for personal data that customers put on devices, with a security annex |
| `refund-and-credit-policy.md` | One page on credit, returned minutes and refunds |
| `security-disclosure-policy.md` | How to report a weakness, with a `security.txt` block |

## Status

- **Not in force.** Nobody has agreed to them and they must not be
  published as they are.
- **Not reviewed by a lawyer.** They were drafted by an AI assistant
  from research notes that themselves say "not legal advice".
- **Placeholders.** Everything in square brackets is to be filled in:
  `[Operator legal name]`, `[registered address]`, `[contact email]`,
  `[abuse email]`, `[security email]`, `[Operator's country]`,
  `[Merchant of record]`, `[Cloud infrastructure provider]`, `[date]`. The repository is public, so
  operator details are filled in only in the published copies, not here
  (CI rejects email addresses).
- **Self-hosting.** People who run the Apache-2.0 code themselves are
  not bound by any of this and may reuse the drafts at their own risk.
- **They describe the service as designed, not as built.** The hosted
  service does not exist yet. See "Facts to confirm" below.

## Decided 2026-12-12

The owner settled these. The documents now carry the final wording and
the `[DECISION ...]` markers for them are gone. A lawyer should still
read the result.

- [x] **T1, T8, T9, T15** Customers: businesses and developers only. No
      consumers. The consumer withdrawal section is replaced by a short
      "no sales to consumers" section (Terms 8), so T9 and T15 no longer
      arise.
- [x] **T2** Minimum age: 18 (Terms 3.2, Privacy 11.1).
- [x] **T3** Outage billing: customers are not charged for the time the
      service itself was down. The software does this now (Terms 7.7,
      Refund policy 3).
- [x] **T4** Credit expires 12 months after the last purchase (Terms
      7.8, Refund policy 1).
- [x] **T5, R2** Unused paid credit is refundable on request and at
      account closure. Promotional credit is not (Terms 7.9, Refund
      policy 4).
- [x] **T6** Negative balance after a chargeback: blocks use until
      settled. Not pursued as a debt (Terms 7.11, Refund policy 6).
- [x] **T14** Liability cap: what the customer paid in the last 12
      months (Terms 15.3). Whether data protection claims get a separate
      cap is still open as D7.
- [x] **T16** Sanctioned countries are blocked. The list is published on
      the site, not written into the terms (Terms 17.4).
- [x] **T18** Governing law and courts: Türkiye, Istanbul (Terms 19.1).
      A lawyer should confirm this suits foreign customers.
- [x] **P5** Audit log, network flow metadata and service logs are kept
      90 days (Privacy 5).
- [x] **D4** Breach notice to customers: within 72 hours (DPA 6.1). Note
      for the lawyer: the customer has 72 hours of its own.
- [x] **A4, A5 (in part)** Attacks, spam and mining: suspended at once
      without notice; the account is closed on a repeat (AUP 5.2, 5.3).
      The rest of A4 and A5 is still open below.
- [x] **S1** Security reports: GitHub private advisories plus an email
      address (Security policy 2.1).
- [x] **S5** No paid rewards for security reports (Security policy 4.5).

## Decisions still open

Each item is marked `[DECISION ...]` in the document named. Several
repeat across documents; decide once.

### Terms of service

- [ ] **T7** Notice of price increases: none, 14 or 30 days.
- [ ] **T10** Whether to offer macOS and the iOS Simulator at all before
      Apple's position is confirmed in writing.
- [ ] **T11** Mac pricing: fixed price per reserved day, or per minute
      with a 24-hour minimum paid up front.
- [ ] **T12** Inactive accounts: never closed, or closed after a period
      with reminders and refund.
- [ ] **T13** Unused credit when we close an account for breach, fraud
      or sanctions: refund, refund less losses, or withhold.
- [ ] **T17** Notice of changes to the terms: 14 or 30 days.
- [ ] **T19** Governing language.

### Acceptable use policy

- [ ] **A1** Crypto: ban mining only, or validators and full nodes too.
- [ ] **A2** Whether permitted third-party security testing needs
      advance notice to us.
- [ ] **A3** Whether we keep a right to inspect a running device on
      specific suspicion, limit it to legal orders, or drop it.
- [ ] **A4** Suspension for breaches other than attacks, spam and
      mining: never any prior notice, or notice where practicable.
- [ ] **A5** Rest of the repeat-offender rule: the period in which a
      repeat counts, whether a repeat of other breaches also closes the
      account, and which breaches close it the first time.
- [ ] **A6** Statement-of-reasons and complaint process, and deadlines,
      if the EU Digital Services Act applies.
- [ ] **A7** Abuse response-time targets.
- [ ] **A8** Register a DMCA agent, or use the general abuse contact.
- [ ] **A9** Whether an EU legal representative under the DSA is needed,
      and who.

### Privacy policy

- [ ] **P1** Data protection officer: required or not.
- [ ] **P2** Sanctions screening: ourselves, the merchant of record, or
      both.
- [ ] **P3** Website cookies and analytics.
- [ ] **P4** Marketing email: none, customers with opt-out, or opt-in.
- [ ] **P6** Retention of account data after closure.
- [ ] **P7** Retention of ledger and purchase records (tax period).
- [ ] **P8** Retention of enforcement, abuse and dispute records.
- [ ] **P9** Any other providers (error tracking, support desk).
- [ ] **P10** Whether to promise customers notice of legal requests.
- [ ] **P11** Transfer mechanism for each leg (customer to operator's
      country; operator to US providers).
- [ ] **P12** Wording and formalities under the operator's home data
      protection law.
- [ ] **P13** Whether US state privacy laws apply.
- [ ] **P14** Appoint EU and UK representatives (GDPR Article 27).

### Data processing agreement

- [ ] **D1** How the DPA is concluded: automatic, click-accept, or
      signed on request.
- [ ] **D2** Assistance: free, or at cost beyond a reasonable effort.
- [ ] **D3** Notice of new sub-processors: 14 or 30 days; channel.
- [ ] **D5** Audits: documents only, or on-site once a year on notice.
- [ ] **D6** Whether to commit to specific regions.
- [ ] **D7** Liability: under the general cap, or a separate one.
- [ ] **D8** Standard contractual clauses: modules, docking clause,
      governing law and courts, supervisory authority; UK addendum;
      Swiss adaptations.
- [ ] **D9** Terms for other regimes (home-country law, US states).
- [ ] **D10** Prepare a transfer impact assessment.
- [ ] **D11** Whether the "planned" list is part of the signed annex or
      only on the security page.

### Refund and credit policy

- [ ] **R1** What one credit unit is worth; refund currency.
- [ ] **R3** Minimum refund amount.
- [ ] **R4** Order in which promotional and paid credit is spent.
- [ ] **R5** Goodwill credit for devices that failed through our fault:
      discretionary, or a fixed rule.
- (Repeats T11, T13.)

### Security disclosure policy

- [ ] **S2** Publish a PGP key for email reports or not.
- [ ] **S3** Response-time targets.
- [ ] **S4** Safe-harbour wording, checked under the operator's home
      law.
- [ ] **S6** Default disclosure period (for example 90 days).
- [ ] **S7** Sign `security.txt` or not.

## Facts to confirm before publishing

Marked `[CONFIRM ...]` in the documents. The drafts describe things the
design notes plan but the software does not do yet. Do not publish a
sentence until it is true.

- [ ] Network flow metadata is collected (AUP 4.2, Privacy 3). Flow
      logs are planned.
- [ ] Automated abuse checks exist (AUP 4.3). Planned.
- [ ] A customer can switch a device's outbound network off (AUP 3.2).
      Planned.
- [ ] A person reviews account suspensions (Privacy 4.2).
- [ ] Identifying details can be detached from the append-only ledger
      after closure (Privacy 5.2).
- [ ] The deletion page, security page, sub-processor list,
      third-party licence inventory and list of blocked countries that
      the documents link to exist.
- [ ] The current links to Apple's macOS and Xcode licence texts (Terms
      12.2).
- [ ] DPA Annex 2 part A still matches the code, and every "gate" in
      part B is done, before the hosted service opens.
- [ ] The merchant of record accepts this business in writing (its
      restricted list includes "VPN, VPS & VDS services"), and the
      description of its role (Terms 7.3, Refund policy) matches its
      terms.
- [ ] Apple has been notified in advance, if macOS is offered.

## Which lawyer gets which question

Taken from "Questions for lawyers" in `docs/legal.md`, with the draft
sections each one should read.

| Lawyer | Questions | Read |
|---|---|---|
| **Apple licensing (US)** | Is there any lawful short-lease model for macOS? May one 24-hour lease contain many short sessions billed by the minute? Does an autonomous agent's work count as software development? May images ship with Xcode and simulators preinstalled, given Xcode's own licence? Does the virtualisation tool's licence allow this use? | Terms section 12; T10, T11 |
| **Microsoft licensing specialist** | Does an agent's session count as "admin purposes" for Remote Desktop? Is the Windows Server, licence-included, one-customer-per-instance model correctly described? | Terms 11.3 |
| **US counsel** | Sanctions and export screening duties for a non-US operator on US infrastructure; which places to block; what the merchant of record's screening covers. DMCA agent and safe harbour. | Terms 17; AUP 2.23, 6.5; T16, A8, P2 |
| **EU and UK counsel** | DSA status as a hosting provider, notice-and-action, statements of reasons, legal representative. Whether the business-only rule (no consumers) is worded well enough, and what applies if a consumer buys anyway. Whether closed-loop credit sold through a merchant of record stays outside e-money rules. GDPR representatives, SCCs, the DPA. Enforceability of the liability cap, the indemnity and the choice of Turkish law and Istanbul courts against customers in the EU and UK. | Terms 7, 8, 15, 16, 19; AUP 5, 6; Privacy policy; DPA; T1, T4, T14, T18, A6, A9, P11, P14, D4, D8 |
| **Home-country counsel (operator's jurisdiction; see `docs/legal.md`)** | Data protection: cross-border transfer rules and registration. Payment services law and prepaid credit. Hosting-provider status and duties. Tax on merchant-of-record payouts. Governing law and language of the contract; credit expiry and refund rules; record retention periods; whether the security safe harbour can be promised. | Terms 7, 19, 20.7; Privacy 5, 7.4; T4, T18, T19, P7, P12, S4 |

## Not covered by these drafts

Items that `docs/legal.md` lists but that are not customer documents, or
that drafting cannot settle:

- Written acceptance from the merchant of record, and advance notice to
  Apple.
- The open Apple questions above; section 12 assumes the conservative
  model.
- Repository documents: NOTICE, trademark note, contributor sign-off
  (DCO), third-party licence inventory.
- Source-code obligations if a device image is ever handed to customers
  as a download (GPL distribution).
- The operator's own tax position.
- A stand-alone "abuse and DSA contact" page and a registered DMCA
  agent: the AUP has the wording and placeholders, not the appointment.
- A transfer impact assessment (D10).
