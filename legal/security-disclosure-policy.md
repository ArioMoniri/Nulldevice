# Nulldevice Security Disclosure Policy

> **Draft for legal review. Not in force. Not legal advice.**
>
> Square brackets are placeholders. `[DECISION: ...]` marks a choice for
> the owner or a lawyer.

Version: [version]. Effective date: [date].

## 1. What this is

1.1. This policy says how to report a security weakness in Nulldevice
and what you can expect from us.

1.2. It covers:

- the hosted service: the API, the console, the MCP endpoint, the
  isolation between devices and between customers, metering and billing;
- the open-source Nulldevice code in the public repository.

1.3. It does not cover our providers' own systems (cloud infrastructure,
merchant of record, email). Report those to them.

1.4. To report abuse coming *from* a Nulldevice device (an attack, spam,
illegal content), write to [abuse email] instead. See the Acceptable Use
Policy.

## 2. How to report

2.1. [DECISION S1: reporting channel. Option A: a private security
advisory on the project's GitHub repository (what the README says
today). Option B: email to [security email]. Option C: both.]

2.2. [If email: encrypt sensitive reports with our key at [link to PGP
key]. DECISION S2: publish a key or not.]

2.3. Do not open a public issue for a security problem.

2.4. Please include:

- what you found and where (URL, API route, version or commit);
- steps to reproduce, or a proof of concept;
- what an attacker could gain;
- the device and account IDs you used, and the time of testing, so we
  can tell your traffic from an attack.

2.5. You may report anonymously. We may then be unable to ask you
questions or credit you.

## 3. Rules for testing

3.1. Use only your own account and your own devices.

3.2. You may try to break out of **your own** device. Stop at the first
proof that you can cross the boundary. Do not go further into the host,
our control systems or another customer's device.

3.3. If you come across other people's data, stop, do not copy or keep
it, and tell us at once.

3.4. Do not:

- degrade the service: no denial-of-service or load tests;
- use social engineering, phishing or physical attacks against us or our
  providers;
- test from a device against third parties;
- run automated scanners at a volume that affects others;
- change or destroy data that is not yours;
- ask for payment as a condition of telling us.

3.5. Paying for the devices you use in testing is normal. If you find a
way not to pay, report it and do not exploit it beyond the proof.

## 4. What we promise

4.1. We acknowledge your report within [DECISION S3: e.g. 3 business
days] and give a first assessment within [e.g. 10 business days].

4.2. We keep you informed until the problem is fixed.

4.3. We credit you in the advisory if you wish.

4.4. **Safe harbour.** If you act in good faith and follow this policy,
we consider your testing authorised. We will not start legal action
against you or report you to law enforcement for it, and we will not
suspend your account under the Acceptable Use Policy for it. If a third
party acts against you for testing that followed this policy, we will
say that you were authorised. [DECISION S4: confirm with a lawyer that
this promise can be made under the law of [Operator's country], and its
wording. We cannot authorise testing of third parties' systems or waive
their rights.]

4.5. **Rewards.** [DECISION S5: Option A: no bounty; thanks and credit
only. Option B: service credit for valid reports. Option C: a paid
bounty with a published scale.]

## 5. Disclosure

5.1. Please give us time to fix the problem before you publish.
[DECISION S6: default period, e.g. 90 days from the report, shorter by
agreement once a fix is released, longer by agreement if the fix is
hard.]

5.2. For flaws in the open-source code we publish a security advisory
with the fix, so that people who run Nulldevice themselves can update.

5.3. If a flaw exposed customers' data we tell the customers affected,
as the Privacy Policy and the Data Processing Agreement require.

## 6. Out of scope

Unless they lead to real impact, we do not treat these as
vulnerabilities:

- output of a device containing misleading text (device output is data
  from the customer's own programs);
- what a customer's own token can do to that customer's own account;
- missing security headers or cookie flags without a working attack;
- version banners, and reports from scanners without a proof of concept;
- rate-limit findings without a security effect;
- anything needing a compromised customer machine or a stolen token;
- weaknesses already listed as open in `docs/security.md`. Reports that
  add a new exploit path for one of them are welcome.

## 7. security.txt

Publish this at `https://[service domain]/.well-known/security.txt`. It
follows RFC 9116. Replace the placeholders, set `Expires` to less than
one year ahead, and renew it before then. Remove the lines that do not
apply after decisions S1 and S2. [DECISION S7: whether to sign the file
with OpenPGP.]

```text
# Nulldevice security contact. See the policy for scope and rules.
Contact: mailto:[security email]
Contact: https://github.com/[organisation]/[repository]/security/advisories/new
Expires: [YYYY-MM-DD]T00:00:00.000Z
Encryption: https://[service domain]/.well-known/pgp-key.txt
Preferred-Languages: en[, other language codes]
Canonical: https://[service domain]/.well-known/security.txt
Policy: https://[service domain]/legal/security-disclosure-policy
Acknowledgments: https://[service domain]/security/thanks
# Abuse coming from our addresses is not a security report. Send it to:
# [abuse email]
```
