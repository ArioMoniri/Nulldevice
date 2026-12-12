# Nulldevice Data Processing Agreement

> **Draft for legal review. Not in force. Not legal advice.**
>
> Square brackets are placeholders. `[DECISION: ...]` marks a choice for
> the owner or a lawyer. Annex 2 lists only measures that exist in the
> software today; planned measures are listed separately and are not
> promises.

Version: [version]. Effective date: [date].

## 1. Parties and scope

1.1. This agreement is between the customer ("you", the controller, or a
processor acting for your own controller) and [Operator legal name],
[registered address] ("we", the processor).

1.2. It is part of the Nulldevice Terms of Service. [DECISION D1: how it
is concluded. Option A: it applies automatically to every customer, with
no signature. Option B: it applies when the customer accepts it in the
console. Option C: signed copies on request only.]

1.3. It applies when device content includes personal data that is
subject to the GDPR, the UK GDPR or another law that requires a contract
of this kind.

1.4. It does not cover data for which we are controller: account,
billing and security-log data. The Privacy Policy covers that.

1.5. If this agreement and the Terms of Service conflict about personal
data in device content, this agreement wins. If the standard contractual
clauses in section 11 conflict with either, the clauses win.

## 2. Details of the processing

| | |
|---|---|
| **Subject matter** | Providing short-lived development and test machines ("devices") on which you and your agents run software |
| **Duration** | For each device, from its start until it is destroyed. For the agreement, as long as you have an account |
| **Nature** | Hosting, storing, transmitting and running, on your instructions given through the API, the CLI or the MCP server. We do not read, analyse, enrich or reuse device content |
| **Purpose** | Software development, build and test, as you decide |
| **Types of personal data** | Whatever you or your agents place on a device. Typically: test data, source code and logs that may contain names, contact details, identifiers or credentials |
| **Categories of data subjects** | Decided by you. Typically: your staff, your contractors, users of the software you are testing |
| **Special categories** | None intended. See 3.4 |

## 3. Your instructions and your duties

3.1. We process device content only on your documented instructions.
Your instructions are: these terms, and each request made through your
account, its tokens or your agents.

3.2. We tell you if we think an instruction breaks data protection law.
We need not follow it until you confirm or change it.

3.3. You are responsible for having a legal basis, for informing the
people concerned, and for deciding whether a short-lived shared-cloud
device is suitable for the data.

3.4. **Keep it minimal.** Devices are for development and test. Use
synthetic or anonymised test data where you can. Do not put special
categories of personal data, data about criminal convictions, payment
card data or regulated health data on a device unless we have agreed in
writing.

3.5. If the law requires us to process device content in another way, we
tell you first unless the law forbids it.

## 4. Our obligations

4.1. **Confidentiality.** Only people who need access to run the service
have it, and they are bound by confidentiality.

4.2. **Security.** We apply the measures in Annex 2, part A. We may
change them if the overall level of protection does not fall.

4.3. **Help with rights requests.** We have no means of finding one
person's data inside device content. If a data subject writes to us
about device content, we pass the request to you where we can identify
you and do not answer it ourselves. You can read, change and delete
device content yourself at any time while the device exists.

4.4. **Help with your own duties.** We give reasonable help with
security, breach notification, impact assessments and consultation with
authorities, taking into account what we know. [DECISION D2: free, or
charged at cost beyond a reasonable effort.]

4.5. **Records.** We keep the records of processing that the law
requires of a processor.

4.6. **Authority requests.** If an authority demands access to device
content, we tell you unless the law forbids it, and we challenge demands
that appear unlawful.

## 5. Sub-processors

5.1. You give general authorisation for us to use sub-processors.

5.2. The current list is in Annex 3 and at [link to sub-processor list].

5.3. We bind each sub-processor by contract to data protection duties
that match this agreement. We remain responsible for what they do.

5.4. **Notice of change.** We announce a new or replaced sub-processor
at least [DECISION D3: 14 / 30] days before it starts handling device
content, by [email to the account address / a page you can subscribe
to].

5.5. **Objection.** You may object in that time on reasonable data
protection grounds. If we cannot meet the objection, your remedy is to
close your account and receive a refund of unused paid credit.

5.6. In an emergency (for example a provider failing) we may switch
first and give notice without delay afterwards.

## 6. Personal data breaches

6.1. We notify you without undue delay, and in any case within 72
hours, after we become aware of a personal data breach affecting device
content. [Note for legal review: you, as controller, have 72 hours of
your own to tell the authority. A lawyer should confirm that 72 hours
for us is acceptable to customers.]

6.2. Notice goes to the email address on your account. Keep it current.

6.3. The notice says what we know: what happened, when, which devices or
accounts, likely effects, what we have done and whom to contact. We
update it as we learn more.

6.4. Because we do not look inside devices, we usually cannot say which
personal data or which people were affected. You must assess that.

6.5. A notice is not an admission of fault.

## 7. Deletion and return

7.1. **Return.** We do not hold device content apart from the device.
You copy out what you need, through the API, before the device ends.

7.2. **Deletion.** Device content is deleted when the device is
destroyed: at the end of its lifetime, on your request, or when your
account is suspended or closed. The machine and its storage are
destroyed or wiped before they serve anyone else. There are no backups.

7.3. We describe exactly what is destroyed and when at [link to deletion
page]. We claim nothing beyond what our infrastructure provider
documents about how it erases storage.

7.4. Closing your account ends all processing of device content. This
agreement then ends, except for duties that by nature continue.

7.5. Logs we keep as controller (program names, network metadata) are
not device content. They follow the retention periods in the Privacy
Policy.

## 8. Audits and information

8.1. We make available the information needed to show we meet this
agreement: this agreement, the security page, the open-source code of
the Nulldevice core, and answers to reasonable written questions.

8.2. We hold no third-party audit report or certification at present.
When we do, we will provide a summary on request under confidentiality.

8.3. [DECISION D5: audit rights. Option A: documents and written answers
only, plus what the standard contractual clauses require. Option B: in
addition, one audit per 12 months, or after a breach, on [30] days'
notice, in business hours, by you or an independent auditor bound by
confidentiality, at your cost, without access to other customers' data
or to our infrastructure provider's premises.]

8.4. Audits of sub-processors are limited to what their terms allow. We
pass on their audit reports where we may.

## 9. International transfers

9.1. We process device content in the United States, in the regions
listed at [link]. [DECISION D6: whether to offer or commit to specific
regions.]

9.2. Our staff, in [Operator's country], can have administrative access
to the systems that run devices. That access counts as a transfer.

9.3. Transfers to sub-processors are made under a lawful mechanism:
standard contractual clauses, or an adequacy decision or framework that
covers the sub-processor.

## 10. Liability

10.1. [DECISION D7: liability under this agreement. Option A: subject to
the cap and exclusions in the Terms of Service. Option B: a separate,
higher cap for data protection claims.] Nothing limits either party's
liability to data subjects or authorities under the law or the standard
contractual clauses.

## 11. Standard contractual clauses

[DECISION D8: complete this section with a lawyer. The entries below are
placeholders showing what must be chosen.]

11.1. **EEA.** Where you are subject to the GDPR and we receive personal
data outside the EEA without an adequacy decision, the European
Commission's standard contractual clauses of 4 June 2021 (Decision
2021/914) are incorporated into this agreement:

- Module [Two (controller to processor)] and, where you are a processor,
  Module [Three (processor to processor)];
- Clause 7 (docking): [applies / does not apply];
- Clause 9(a): [Option 2, general authorisation], notice period as in
  5.4;
- Clause 11 (independent dispute body): [does not apply];
- Clause 17: governed by the law of [EU member state];
- Clause 18: courts of [EU member state];
- Annex I: the parties as in 1.1; the details in section 2; competent
  supervisory authority [authority];
- Annex II: Annex 2 of this agreement;
- Annex III: Annex 3 of this agreement.

11.2. **UK.** Where the UK GDPR applies, the UK International Data
Transfer Addendum (version B1.0) is incorporated, with the tables
completed from 11.1 and [neither party / importer / exporter] able to
end it under its section 19.

11.3. **Switzerland.** Where the Swiss Federal Act on Data Protection
applies, the clauses in 11.1 apply with the adaptations required by the
Swiss authority. [Confirm wording.]

11.4. **Other laws.** [DECISION D9: whether to add terms for other
regimes, including [home-country data protection law] and US state
laws.]

11.5. A transfer impact assessment for [Operator's country] and the
United States is available on request. [DECISION D10: prepare one.]

## Annex 1. Parties and processing

See sections 1.1 and 2. Contact for the processor: [contact email].
Contact for the controller: the email address on the account.

## Annex 2. Security measures

Drawn from the project's security review (`docs/security.md`) as of
[date]. That review states that the software is safe today for a single
person or team running their own agents, and **not yet safe to rent to
strangers**. The hosted service must not open until the planned measures
marked "gate" are in place. Update this annex at that time, moving each
item to part A only when it exists.

### Part A. In place today

**Access to accounts**

- A separate account and access token for each customer.
- Tokens are stored only as hashes. Token comparison was reviewed and
  found sound. Tokens set by hand must be at least 24 characters.
- Every API route checks that the device belongs to the caller. Another
  customer's device answers as if it did not exist.
- A separate operator token for administration, distinct from customer
  tokens.
- The operator can disable an account, which destroys its devices at
  once.

**Devices**

- A machine serves one customer at a time. This is a design rule carried
  in the driver contract.
- Every device has a fixed lifetime and ends by itself when it is over.
- Devices left over after a crash are found and removed at start-up.
  Failed deletions are retried.
- Device IDs are random and were reviewed as such.
- A limit on devices per account, and at most four commands at once per
  device.
- Idle connections time out.

**Limits against overload and leakage**

- Limits on the size of command input, command output, uploads and
  downloads.
- Process limits that contain fork bombs; memory limits without swap.
- Internal error text from the host is logged and not returned to
  callers.
- Output from a device is marked as device data, not as a message from
  the server.

**Logging**

- An audit log per account of device and file events and the program
  name of each command. Command arguments are not recorded, because they
  carry secrets. The log rotates.
- An append-only ledger of balance changes that refuses to load if
  damaged.

**Development practice**

- The core is open source and has had three independent security review
  rounds, with fixes covered by tests.
- The server is one binary using only the language's standard library,
  with no third-party modules.
- Build inputs are pinned to exact versions, and new releases are not
  adopted until 14 days old.
- Automated checks reject credentials and private identifiers in the
  source repository.

**Infrastructure**

- Infrastructure is defined in code. Its state is stored encrypted, with
  versioning, with public access blocked and over TLS only.
- A private network in which no subnet hands out public addresses.
- Operator roles limited by an allow-list permissions boundary to named
  regions and tagged resources.
- The cloud account's management events are recorded by an audit trail.

### Part B. Planned, not yet in place

Not commitments. Listed so that the reader is not misled.

- **Gate:** a virtual machine or dedicated physical host per device,
  never a shared-kernel container, in the hosted service. (The guest
  agent and driver exist; the machine provisioner does not.)
- **Gate:** no cloud credentials reachable from a device; metadata
  service off or restricted; a firewall group per device with no traffic
  between devices.
- **Gate:** outbound traffic rules: private ranges, the metadata address
  and the control plane denied; mail ports blocked; bandwidth capped.
- **Gate:** network flow logs.
- **Gate:** limits on request rate and on outbound traffic per account.
- **Gate:** an audit log that the operator of the server cannot edit.
- **Gate:** automated abuse alarms (sustained full CPU, mining pools,
  port scans, connection floods).
- **Gate:** a published statement of exactly what is destroyed and when.
- Encryption of the audit log at rest, and documented access limits on
  it.
- Disk quota per device switched on by default.
- A command time limit enforced outside the device.
- A pool of outbound addresses.
- Wipe confirmation for Apple hardware between customers, with hosts
  taken out of service if the wipe cannot be confirmed.
- Credentials added by a proxy outside the device so they never enter
  it.
- Managed threat detection for the cloud account (currently declined).
- A third-party security audit or certification.

[DECISION D11: whether to publish part B in the signed agreement or keep
it on the security page only.]

## Annex 3. Sub-processors

| Category | Name | Location | What it does with device content |
|---|---|---|---|
| Cloud infrastructure provider | [Cloud infrastructure provider] | United States, [regions] | Runs the machines, storage and network on which devices run |
| [Any other that touches device content] | | | |

The merchant of record and the email delivery provider do not receive
device content. They are listed in the Privacy Policy.
