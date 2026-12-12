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
      months (Terms 15.3). Data protection claims fall under the same
      cap (D7).
- [x] **T16** Sanctioned countries are blocked. The list is published on
      the site, not written into the terms (Terms 17.4).
- [x] **T18** Governing law and courts: Türkiye, Istanbul, for
      customers outside Türkiye too (Terms 19.1).
- [x] **P5** Audit log, network flow metadata and service logs are kept
      90 days (Privacy 5).
- [x] **D4** Breach notice to customers: within 72 hours (DPA 6.1). Note
      for the lawyer: the customer has 72 hours of its own.
- [x] **A4** Attacks, spam and mining: suspended at once without
      notice. Lower-risk breaches: notice before suspension where
      practicable (AUP 5.2).
- [x] **A5** A repeat of an attack, spam or mining closes the account.
      "Repeat" means within 12 months. Serious breaches close the
      account the first time (AUP 5.3).
- [x] **S1** Security reports: GitHub private advisories plus an email
      address (Security policy 2.1).
- [x] **S5** No paid rewards for security reports (Security policy 4.5).

- [x] **T7, T17** 30 days' notice before a price rise or a change to
      the terms (Terms 7.12, 18.1).
- [x] **T10** macOS and the iOS Simulator are offered now, without
      waiting for Apple's written confirmation. Owner's decision.
      Customers must accept Apple's macOS and Xcode licence terms (Terms
      12).
- [x] **T11** Mac pricing: per minute, no minimum period (Terms 12.3,
      12.10, Refund policy 3).
- [x] **T12** Inactive accounts are never closed. Credit still expires
      (Terms 13.5).
- [x] **T13** Closure for breach: unused paid credit is refunded less
      our losses (Terms 13.8, Refund policy 7).
- [x] **T19** Governing language: English (Terms 20.7).
- [x] **A1** Crypto mining and validators are banned. Test chains are
      allowed (AUP 2.10).
- [x] **A2** Customers must tell us before security tests against third
      parties (AUP 3.4).
- [x] **A3** We look inside a running device only on a legal order or in
      an emergency (AUP 4.4).
- [x] **A6** Complaints about our decisions: open for 6 months, reviewed
      by a person (AUP 5.4).
- [x] **A7** Abuse reports answered in 1 business day; 24 hours for
      attacks and child sexual abuse material (AUP 6.3).
- [x] **A8** A US DMCA agent will be registered (AUP 6.5).
- [x] **A9, P14** EU and UK representatives are appointed before we take
      customers there (AUP 6.6, Privacy 10).
- [x] **P1** No data protection officer (Privacy 1.3).
- [x] **P2** Sanctions screening: by the merchant of record, plus our
      country block (Privacy 3, Terms 17.4).
- [x] **P3** Strictly necessary cookies only (Privacy 3.3).
- [x] **P4** No marketing email (Privacy 3.4).
- [x] **P6** Account data is deleted 30 days after closure (Privacy 5).
- [x] **P7** Ledger and tax records are kept 10 years (Privacy 5).
- [x] **P8** Enforcement, abuse and dispute records are kept 12 months
      (Privacy 5).
- [x] **P9** No other providers beyond those listed (Privacy 6.2).
- [x] **P10** We tell customers about legal requests where the law
      allows (Privacy 6.4).
- [x] **P11, D8, D10** No cross-border transfer clauses are added.
      Owner's decision. The standard contractual clauses placeholders
      and the transfer impact assessment are gone (Privacy 7.2, DPA 11).
      One "note for legal review" in DPA 11 asks a lawyer to confirm
      this for EU and UK customers.
- [x] **P12, D9, P13** No separate Turkish or US-state privacy sections
      (Privacy 7.3, 9.5, DPA 11.2).
- [x] **D1** The DPA applies automatically on sign-up (DPA 1.2).
- [x] **D2** Help with data requests: free within reason, then at cost
      (DPA 4.4).
- [x] **D3** 30 days' email notice of new sub-processors (DPA 5.4).
- [x] **D5** Audits by documents only (DPA 8.3).
- [x] **D6** No region commitment (DPA 9.1).
- [x] **D7** Liability: same cap as the Terms (DPA 10.1).
- [x] **R1** One credit unit is one US cent. Refunds are in US dollars
      (Refund policy 1).
- [x] **R3** No minimum refund (Refund policy 4).
- [x] **R4** Promotional credit is spent first, then the oldest paid
      credit (Refund policy 4).
- [x] **R5** Goodwill credit is at our discretion (Refund policy 5).
- [x] **S2, S7** No PGP key and no signed `security.txt` (Security
      policy 2.2, 7).
- [x] **S3** Reports acknowledged in 3 business days, assessed in 10
      (Security policy 4.1).
- [x] **S4** Good-faith researchers are not pursued (Security policy
      4.4).
- [x] **S6** Public disclosure after 90 days (Security policy 5.1).

## Decisions still open

**1 decision is still open.** It is marked `[DECISION ...]` in the
document named.

### Data processing agreement

- [ ] **D11** Whether the "planned" list is part of the signed annex or
      only on the security page.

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
- [ ] Apple has been notified. macOS is offered without waiting for
      Apple's written confirmation (T10).

## Which lawyer gets which question

Taken from "Questions for lawyers" in `docs/legal.md`, with the draft
sections each one should read.

| Lawyer | Questions | Read |
|---|---|---|
| **Apple licensing (US)** | Is there any lawful short-lease model for macOS? May one 24-hour lease contain many short sessions billed by the minute? Does an autonomous agent's work count as software development? May images ship with Xcode and simulators preinstalled, given Xcode's own licence? Does the virtualisation tool's licence allow this use? | Terms section 12; T10, T11 |
| **Microsoft licensing specialist** | Does an agent's session count as "admin purposes" for Remote Desktop? Is the Windows Server, licence-included, one-customer-per-instance model correctly described? | Terms 11.3 |
| **US counsel** | Sanctions and export screening duties for a non-US operator on US infrastructure; which places to block; what the merchant of record's screening covers. DMCA agent and safe harbour. | Terms 17; AUP 2.23, 6.5; T16, A8, P2 |
| **EU and UK counsel** | DSA status as a hosting provider, notice-and-action, statements of reasons, legal representative. Whether the business-only rule (no consumers) is worded well enough, and what applies if a consumer buys anyway. Whether closed-loop credit sold through a merchant of record stays outside e-money rules. GDPR representatives, SCCs, the DPA. Enforceability of the liability cap, the indemnity and the choice of Turkish law and Istanbul courts against customers in the EU and UK. | Terms 7, 8, 15, 16, 19; AUP 5, 6; Privacy policy; DPA; T1, T4, T14, T18, A6, A9, P11, P14, D4, D8 |
| **Home-country counsel (operator's jurisdiction; see `docs/legal.md`)** | Data protection: cross-border transfer rules and registration. Payment services law and prepaid credit. Hosting-provider status and duties. Tax on merchant-of-record payouts. Governing law and language of the contract; credit expiry and refund rules; record retention periods; whether the security safe harbour can be promised. | Terms 7, 19, 20.7; Privacy 5, 7.3; T4, T18, T19, P7, P12, S4 |

## Not covered by these drafts

Items that `docs/legal.md` lists but that are not customer documents, or
that drafting cannot settle:

- Written acceptance from the merchant of record, and advance notice to
  Apple.
- The open Apple questions above. Section 12 no longer follows the
  conservative model: macOS is offered per minute with no minimum
  period (T10, T11).
- Repository documents: NOTICE, trademark note, contributor sign-off
  (DCO), third-party licence inventory.
- Source-code obligations if a device image is ever handed to customers
  as a download (GPL distribution).
- The operator's own tax position.
- A stand-alone "abuse and DSA contact" page and a registered DMCA
  agent: the AUP has the wording and placeholders, not the appointment.
  The agent and the EU and UK representatives must be in place before
  the wording is published (A8, A9, P14).
