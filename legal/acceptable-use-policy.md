# Nulldevice Acceptable Use Policy

> **Draft for legal review. Not in force. Not legal advice.**
>
> Square brackets are placeholders. `[DECISION: ...]` marks a choice for
> the owner or a lawyer. `[CONFIRM: ...]` marks a fact to check against
> the running service before publishing.

Version: [version]. Effective date: [date].

## 1. Scope

1.1. This policy is part of the Nulldevice Terms of Service. It applies
to everything done through your account, its tokens or your agents,
including autonomous AI agents.

1.2. Nulldevice devices are for software development, build and test
work. Anything else is outside the permitted use, whether or not it is
listed below.

1.3. Our infrastructure provider holds us responsible for what we allow
others to do on its network. This policy mirrors its rules. Where its
policy is stricter, its policy applies.

1.4. "I did not know my agent was doing that" is not a defence. Give
your agents these rules.

## 2. What you must not do

**Attacks on others**

2.1. Attack, disrupt or overload any system, network or service you do
not own. This includes denial-of-service attacks and connection floods.

2.2. Scan or probe ports, hosts or networks you do not own, or search
them for vulnerabilities.

2.3. Access, or try to access, any system, account or data without
permission.

2.4. Credential stuffing, password spraying, brute-forcing logins, or
testing stolen credentials or card numbers.

**Malware**

2.5. Distribute or host malware, or run command-and-control, botnet,
phishing or exploit-delivery infrastructure.

**Mail and spam**

2.6. Send email from a device, whether bulk or single. Outbound mail
ports are blocked. Test mail against a mock or a mail-testing service
through its API.

2.7. Send spam or unsolicited bulk messages by any channel.

**Using devices as a network exit**

2.8. Run or resell a proxy, VPN, Tor relay or exit node, tunnel or any
other traffic relay for other people or other systems.

2.9. Use devices to hide where traffic comes from, to rotate addresses,
to get around another service's blocks or rate limits, or to evade a ban.

**Resource abuse**

2.10. Mine cryptocurrency, or run proof-of-work, proof-of-storage or
similar workloads. [DECISION A1: ban mining only, or also validators and
full nodes. Running a local test chain for development stays allowed.]

2.11. Use devices as general hosting: production services, public
websites, file sharing, media streaming, game servers, or remote
desktops for people.

2.12. Resell, sublicense or share devices or account access with third
parties, unless we have agreed in writing.

**Illegal and harmful content**

2.13. Create, store, send or request child sexual abuse material. We
report it to the competent authorities and close the account. There is
no warning and no exception.

2.14. Store or distribute any other content that is illegal where you
are, where we are or where the device runs. This includes content that
infringes copyright or other rights.

2.15. Use the Service to defraud, harass, threaten or unlawfully track
people.

**Scraping**

2.16. Scrape or crawl in breach of law, of a site's terms that bind you,
or of technical access controls. Collecting personal data without a
legal basis is included.

**Our platform and other customers**

2.17. Break out of a device, or try to. Attack the isolation, the host,
the guest agent or our control systems.

2.18. Probe, reach or interfere with other customers' devices or data.

2.19. Reach cloud metadata addresses, private network ranges or our
internal systems from a device.

2.20. Get around limits, quotas, blocks, metering or billing. This
includes opening several accounts and tampering with the device's
lifetime or time limits.

2.21. Use the Service to build a list of our addresses, or to get them
blocked by third parties.

**Licences**

2.22. Break the licence of software on a device. See "Third-party
software" and "Apple software" in the Terms of Service. In particular:
no general computing or remote-desktop use of macOS, and no use of
anyone else's Apple ID.

**Sanctions and export**

2.23. Use the Service in breach of sanctions or export control law, or
to help anyone evade them.

**High-risk use**

2.24. Use the Service where a failure could cause death, injury or
serious physical or environmental damage: for example to control
medical, transport, industrial, energy or weapons systems. Building and
testing software for such fields is allowed; depending on a device to
run it is not.

## 3. Security research

3.1. Security testing is allowed only:

(a) against your own device, from inside it or from another device of
yours, without touching the host, the isolation or the network beyond
it; or

(b) against a system whose owner has given you written permission that
you can show us on request.

3.2. Testing of malware samples is allowed only inside a device with
outbound networking switched off [CONFIRM: that this control exists at
launch], and never with live command-and-control traffic.

3.3. Testing of Nulldevice itself (isolation, control systems, billing)
is covered by the Security Disclosure Policy, not by this section. Read
it first.

3.4. [DECISION A2: whether permitted security testing against third
parties under 3.1(b) needs advance notice to us, as some cloud providers
require, or no notice.]

3.5. Third parties' rules still apply. Permission from a target does not
override our infrastructure provider's testing policy.

## 4. What we monitor

4.1. We do not read the contents of your devices in normal operation.

4.2. We record:

- account events: device created, extended, destroyed; file transfers
  (path and size); sign-in and token events;
- for each command run through our API, the **name of the program**, the
  time and the result code. We do **not** record command arguments or
  output, because they often contain secrets;
- **network metadata** for each device: source and destination address
  and port, protocol, byte counts, times. We do not record the content
  of traffic. [CONFIRM: flow logging is planned in `docs/security.md`
  and must exist before this line is published.]
- resource use: CPU, memory, disk and bandwidth.

4.3. We use automated checks on this data to find abuse: for example
sustained full CPU, connections to known mining pools, port-scan
patterns and connection floods. [CONFIRM: planned, not yet built.]

4.4. If we have a specific reason to suspect a serious breach, or a
legal duty, we may inspect a running device or its network traffic as
far as needed. We keep a record when we do. [DECISION A3: keep this
right, limit it to legal orders and emergencies, or drop it and rely on
metadata and suspension only.]

4.5. The Privacy Policy says how long these records are kept.

## 5. Enforcement

5.1. We choose the step that fits the risk. We do not have to go through
them in order.

1. **Block.** We block the traffic or destination.
2. **Warn.** We tell you and ask you to stop.
3. **Stop the device.** The device is destroyed. Its data is gone.
4. **Suspend the account.** All devices are destroyed, tokens stop
   working, credit cannot be spent.
5. **Close the account.**
6. **Report.** We report to authorities where the law requires it or
   where there is a threat to life or safety, and we answer valid legal
   requests.

5.2. **We may act at once and without notice** when there is a risk to
others, to the Service or to our standing with our providers. **For
attacks on others (2.1 to 2.4), spam (2.7) and mining (2.10) we suspend
the account at once, without notice.** [DECISION A4: for other,
lower-risk breaches: no prior notice in any case, or notice "where
practicable".]

5.3. **Repeat breaches.** If an attack, spam or mining happens again
after a suspension, we close the account. [DECISION A5: the rest of the
repeat-offender rule. Whether a repeat counts only within a period, for
example [12] months; whether a repeat of other breaches also leads to
closure; and whether the most serious breaches (for example 2.5, 2.17,
2.18) lead to closure the first time.]

5.4. **Statement of reasons.** When we restrict your account we tell you
what we did, why, on what facts and which rule, unless the law forbids
us to say or the account exists only for abuse. You may contest the
decision at [abuse email] within [6 months]; a person reviews it.
[DECISION A6: the complaint process and deadlines needed if the EU
Digital Services Act applies to us as a hosting provider.]

5.5. Credit for devices stopped because of a breach is not returned. The
Terms of Service say what happens to unused credit when an account is
closed for a breach.

5.6. You remain responsible for the cost and harm your breach causes to
us and to others.

## 6. Reporting abuse

6.1. If traffic or content from Nulldevice is harming you, write to
**[abuse email]**.

6.2. Please include:

- the source address and port, the destination address and port;
- the date and time with time zone;
- what happened, with logs or message headers;
- for illegal content: where exactly it is, why you consider it illegal,
  and your name and contact details (not required for reports of child
  sexual abuse material).

6.3. Response times: [DECISION A7: stated targets. Example: we
acknowledge within [1 business day]; reports of active attacks and of
child sexual abuse material are handled within [24 hours].]

6.4. We tell the reporter what we decided, where the law requires it.

6.5. **Copyright.** Send copyright notices to [copyright agent name and
address / abuse email]. [DECISION A8: register a DMCA agent with the US
Copyright Office and publish the agent here, or handle copyright through
the general abuse contact only.]

6.6. **Authorities and EU contact point.** Authorities may contact us at
[contact email] in [languages]. Our legal representative in the EU is
[EU legal representative]. [DECISION A9: whether a DSA legal
representative is required and who it is.]

6.7. To report a security weakness in Nulldevice itself, use the
Security Disclosure Policy instead.

## 7. Changes

We may update this policy as abuse patterns and our providers' rules
change. The Terms of Service say how we announce changes.
