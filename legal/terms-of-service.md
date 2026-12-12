# Nulldevice Terms of Service

> **Draft for legal review. Not in force. Not legal advice.**
>
> First draft written from the project's own design notes. Square brackets
> are placeholders. `[DECISION: ...]` marks a choice for the owner or a
> lawyer. `[CONFIRM: ...]` marks a statement of fact to check against the
> running service before publishing.

Version: [version]. Effective date: [date].

## 1. Who we are and what this is

1.1. These terms are a contract between you and [Operator legal name],
[registered address] ("we", "us").

1.2. They cover the hosted Nulldevice service: the API, the command-line
tool, the MCP server and the console when used against our servers (the
"Service").

1.3. The Nulldevice core is open source under the Apache-2.0 licence. If
you run it yourself on your own machines, these terms do not apply to you.
The Apache-2.0 licence does.

1.4. These documents are part of these terms: the Acceptable Use Policy,
the Refund and Credit Policy and, where it applies, the Data Processing
Agreement. The Privacy Policy explains how we handle personal data; it is
a notice, not a contract.

1.5. You accept these terms when you create an account, buy credit or use
the Service, whichever comes first.

## 2. The Service

2.1. We rent short-lived machines ("devices") for software development,
build and test work. You, or software acting for you, ask for a device,
use it for a limited time, and it is destroyed.

2.2. Devices are offered on the platforms listed on our website at the
time. Not every platform is available at all times or in all regions.

2.3. A machine serves one customer at a time. It is destroyed or wiped
before it serves anyone else.

2.4. Every device has a fixed lifetime, chosen when it starts and capped
by us. You can extend it while it runs, up to the cap. When the lifetime
ends the device is destroyed without further notice.

2.5. We may set limits: devices per account, commands at once, sizes of
uploads and downloads, request rates, outbound network traffic and
blocked destinations. Current limits are shown by the API.

## 3. Who may use the Service

3.1. You must be able to enter a binding contract. The Service is for
businesses and developers only. You confirm that you use it for your
business, trade or profession, and not as a consumer. See section 8.

3.2. You must be at least 18 years old.

3.3. If you use the Service for an organisation, you confirm you may bind
it, and "you" means that organisation.

3.4. You may not use the Service if section 17 (export control and
sanctions) bars you.

## 4. Accounts and tokens

4.1. Give accurate account details and keep them current.

4.2. Access is by token. A token is a password for your whole account:
whoever holds it can start, enter and destroy your devices and spend your
credit.

4.3. Keep tokens secret. Do not put them in public repositories, in
prompts sent to third parties, or on devices unless needed there.

4.4. Rotate tokens regularly, and at once if one may have leaked. Tell us
at [contact email] if you think someone else has used your account.

4.5. We store only a hash of each token. We cannot show you a token again
after it is issued.

4.6. One account per person or organisation, unless we agree otherwise.
You may not open a new account to get around a limit, a suspension or a
negative balance.

## 5. Your agents

5.1. The Service is built to be driven by software, including autonomous
AI agents.

5.2. **Anything done through your account, its tokens or your agents,
including autonomous AI agents, is your action.** That holds whether or
not you told the agent to do it, expected it or knew about it.

5.3. You choose your agents, their models, prompts, tools and
permissions. You are responsible for supervising them and for what they
spend.

5.4. An agent's mistake, a misleading input (including "prompt
injection") or a fault in an AI model is not a reason for a refund of
credit already used, and does not excuse a breach of these terms.

5.5. Text returned from a device (command output, file contents, error
messages) is produced by programs on the device. It is not a statement or
instruction from us. Have your agent treat it as data.

## 6. Permitted use

6.1. You may use the Service only for software development, build and
test work, and the tools needed for that.

6.2. The Service is not general-purpose hosting. Do not use it to run
production systems, public websites, long-lived services or remote
desktops for people.

6.3. You must follow the Acceptable Use Policy. It lists what is
forbidden and how we enforce it.

6.4. You are responsible for having the right to use the code, data and
software you bring to a device.

## 7. Credit and payment

7.1. **Prepaid credit.** The Service is paid for with credit bought in
advance. Prices are shown on our website and by the API, in credit units
per minute for each platform.

7.2. **What credit is.** Credit is a prepayment for our Service and
nothing else. It can be spent only with us. It is not money, electronic
money, a deposit or a stored-value instrument. It earns no interest. It
cannot be transferred, sold, gifted, pledged or moved between accounts.
It cannot be exchanged for cash except as section 7.9 and the Refund and
Credit Policy say.

7.3. **Who sells it.** Credit is sold by [Merchant of record] as merchant
of record. It takes your payment, charges any sales tax or VAT, issues
your receipt and handles card refunds and disputes. Its own terms apply
to the purchase. We deliver the Service and keep your credit balance. We
do not receive or store your card details.

7.4. **Pay up front per device.** When a device starts, the price of its
whole requested lifetime is taken from your balance. An extension is paid
the same way. A device does not start, and is not extended, if your
balance is too low.

7.5. **Per started minute.** Use is counted in whole minutes. A minute
that has started counts in full.

7.6. **Unused minutes come back.** When a device ends before its paid
lifetime, the unused whole minutes are returned to your balance. This is
automatic.

7.7. **If our side fails.** If a device is lost because our systems
failed, we return the unused whole minutes. You are not charged for the
time our own systems were down. You pay only for the minutes up to the
moment our systems were last known to be working.

7.8. **Expiry.** Credit expires 12 months after your last purchase of
credit. Each new purchase starts the 12 months again for your whole
balance. Expired credit is removed from your balance.

7.9. **Refunds of unused credit.** Unused paid credit is refundable. You
can ask for it back at any time while your account is open. If you close
your account, or we close it other than for a serious breach, we refund
the unused paid credit. See the Refund and Credit Policy for how.
Promotional or free credit is never refunded.

7.10. **Chargebacks and reversed payments.** Talk to us first; we will
usually fix a billing problem faster than your bank. If a payment is
disputed, the credit from that purchase is held and cannot be spent while
the dispute is open. If the payment is reversed or refunded, the credit
is removed.

7.11. **Negative balance.** If removed credit was already spent, your
balance goes below zero. You cannot start devices until it is back at
zero or above. You can settle it by buying credit. We do not pursue a
negative balance as a debt. Repeated disputes may lead to suspension or
closure.

7.12. **Price changes.** We may change prices. A change does not affect
a device already running, or the amount of credit you hold. [DECISION
T7: notice of price increases. Options: effective on publication; [14]
or [30] days' notice.]

7.13. **Taxes.** Prices exclude taxes unless stated. The merchant of
record adds the tax that applies to your purchase.

## 8. No sales to consumers

8.1. We sell the Service only to businesses and developers who use it
for their business, trade or profession.

8.2. We do not sell to consumers. A consumer is a person who buys for
purposes outside their business, trade or profession. If that is you, do
not open an account or buy credit.

8.3. These terms therefore contain no consumer withdrawal period.
Section 7.9 still lets you ask for your unused paid credit back.

## 9. Devices are temporary

9.1. A device and everything on it is destroyed when its lifetime ends,
when you destroy it, when your account is suspended or closed, or when
we must stop it for safety or maintenance.

9.2. There are no backups and no snapshots for you. We cannot recover
anything from a destroyed device.

9.3. **Do not store on a device anything you cannot afford to lose.**
Copy results out before the device ends.

9.4. Devices can also be lost without warning: hardware fails, hosts are
restarted, our control system restarts. This is normal for the Service
and is why section 9.3 matters.

9.5. What "destroyed" means for each platform, and what we do not
promise, is set out at [link to deletion page]. We do not promise more
than our infrastructure provider documents.

## 10. Your content and your credentials

10.1. You keep all rights in the code, files and data you put on devices
("Your Content"). You give us only the permission needed to run the
Service for you.

10.2. We do not look inside devices in normal operation. What we record
is described in the Acceptable Use Policy and the Privacy Policy.

10.3. **Credentials you put on a device are your risk.** That includes
API keys, signing keys, access tokens, passwords and cloud credentials.
Use short-lived, narrowly scoped credentials. Revoke them when the device
ends. Do not put a credential on a device that would cause serious harm
if exposed.

10.4. If Your Content includes personal data that we process for you,
the Data Processing Agreement applies.

10.5. If you send us feedback, we may use it without owing you anything.

## 11. Third-party software on devices

11.1. Devices come with software from third parties. Each is under its
own licence, which applies to you as well as to us. A list is at [link
to third-party licence inventory].

11.2. **Linux.** Devices run official distribution images. Open-source
licences apply to the software in them.

11.3. **Windows.** Windows devices run Windows Server, licensed to us by
our infrastructure provider. You may use it only on the device, only
through the Service, and only while the device exists. You may not copy
it off the device, use it as a desktop for people, or use Remote Desktop
other than as Microsoft's terms allow. We do not offer desktop editions
of Windows. Software you install on a Windows device needs your own
licence.

11.4. **Android.** Android devices run emulator images built from the
Android Open Source Project. They do not include Google's apps, Google
Play or Google APIs. Do not install them unless you hold the right to.

11.5. **Software you install.** You are responsible for the licence of
everything you or your agents install on a device.

11.6. **Apple.** Section 12 applies to macOS and the iOS Simulator.

## 12. Apple software

**This section applies only if and when we offer macOS or iOS Simulator
devices. They are not offered until we say so on our website.**

[DECISION T10: whether to offer Apple platforms at all before Apple's
position is confirmed in writing, and on which of the open questions in
`docs/legal.md` to wait. This section is written for the conservative
model: one whole Mac, one customer, at least 24 hours.]

12.1. macOS and the iOS Simulator run on Apple hardware under Apple's
macOS Software License Agreement, including its terms on "Leasing for
Permitted Developer Services". If Xcode is on the Mac, Apple's Xcode and
Apple SDKs Agreement applies too.

12.2. **You agree to Apple's terms.** Before your first use you must
accept the macOS Software License Agreement and, where Xcode is present,
the Xcode and Apple SDKs Agreement, as published at
<https://www.apple.com/legal/sla/> and
<https://www.apple.com/legal/sla/docs/xcode.pdf> [CONFIRM: current
links]. We record your acceptance. You are bound by those terms directly,
as if you were the licensee of that copy.

12.3. **A whole Mac, for at least 24 hours.** You reserve one whole Mac.
The minimum reservation is 24 consecutive hours. It cannot be shortened,
and ending early does not return the minimum. Within the reservation you
may start and stop as many sessions as you like.

12.4. **Sole use.** During the reservation you have sole and exclusive
use and control of that Mac and the Apple software on it. Nobody else is
on it. We give only administrative support.

12.5. **Development and test only.** You may use the Mac only for
continuous integration, building software from source, automated testing
of software, and running the developer tools needed for those. You may
not use it for general computing, as a remote desktop, for service
bureau, time-sharing or terminal sharing, or to serve other people.

12.6. **Apple IDs and signing.** We put no Apple ID of ours on the Mac.
If you sign in, use only an Apple ID or developer account that is your
own or your organisation's. Do not use anyone else's Apple ID. Sign with
your own certificates. Sign out and remove keys before the reservation
ends.

12.7. **No sub-leasing.** You may not rent, lend or resell the Mac, the
Apple software or access to them.

12.8. **Settings we keep.** System Integrity Protection stays on. You
may not ask us to disable Apple's security features.

12.9. **After the reservation.** The Mac is wiped before anyone else
uses it. The wipe can take hours and nothing can be recovered.

12.10. **Billing.** [DECISION T11: how Mac reservations are priced.
Option A: a fixed price per reserved day, paid up front. Option B: per
minute of the reservation with a 24-hour minimum paid up front. The
general rule in section 7.6 (unused minutes returned) does not apply to
the 24-hour minimum.]

12.11. If Apple's terms and these terms conflict about Apple software,
Apple's terms win. If Apple changes its terms, or tells us this offer is
not allowed, we may change or withdraw it at once and will refund unused
reservations.

## 13. Suspension and ending

13.1. **You may stop at any time.** Destroy your devices and ask us to
close the account at [contact email]. Section 7.9 covers unused credit.

13.2. **We may suspend at once, without notice,** your account, a token
or a device if: we reasonably suspect a breach of the Acceptable Use
Policy; your use threatens the Service, other customers or third
parties; a payment is disputed or your balance is negative; the law or
our infrastructure provider requires it; or section 17 applies.
Suspension destroys your running devices.

13.3. Where the law requires it, we give you a statement of reasons and
a way to contest the decision. The Acceptable Use Policy describes this.

13.4. **We may close your account** for serious or repeated breach, for
fraud, or if we must by law. We may also close it for any other reason
on [30] days' notice.

13.5. [DECISION T12: inactive accounts. Options: never closed; closed
after [24] months without use or top-up, after [two] email reminders,
with unused paid credit refunded or handled as local law requires.]

13.6. **We may stop offering the Service,** or a platform, on [30] days'
notice where we can. We then refund unused paid credit.

13.7. **After closure.** Your devices are destroyed. We keep account,
billing and log records for the periods in the Privacy Policy. Sections
5, 7.10, 7.11, 10.3, 14, 15, 16 and 19 continue to apply.

13.8. If we close your account for a serious breach, fraud or sanctions,
[DECISION T13: unused paid credit is refunded anyway / is refunded less
our losses from the breach / is withheld where the law allows or
requires].

## 14. No service level, no warranty

14.1. **There is no service level agreement.** We do not promise that
the Service, a platform or a device will be available, will start within
any time, will run for its whole lifetime or will perform at any speed.

14.2. The Service is provided "as is" and "as available". To the extent
the law allows, we give no warranties, express or implied, including
merchantability, fitness for a particular purpose, non-infringement and
uninterrupted or error-free operation.

14.3. We do not promise that the isolation between devices, or any
security measure, cannot be defeated. We describe our measures honestly
at [link to security page].

14.4. The Service is not designed for, and must not be used for, any use
where failure could cause death, injury, or serious physical or
environmental damage.

14.5. Early or "beta" platforms and features may change or disappear
without notice.

## 15. Limit of our liability

15.1. Nothing in these terms limits liability that cannot be limited by
law, such as for fraud, for death or personal injury caused by
negligence, or for intent or gross negligence where the law says so.

15.2. Subject to 15.1, we are not liable for: lost profits, revenue,
savings or business; lost or corrupted data, code or build results; the
cost of redoing work; exposure of credentials you put on a device; what
your agents did; or any indirect, special or consequential loss.

15.3. Subject to 15.1, our total liability to you for everything arising
from the Service in any 12 months is limited to the amount you paid for
credit in the 12 months before the event.

15.4. Your first remedy for a device that failed is the return of unused
minutes under section 7.

## 16. Indemnity

16.1. You will defend us and pay our reasonable costs, losses and
damages for any claim by a third party, or any penalty from an authority
or from our infrastructure or payment providers, that arises from:

(a) anything done through your account, your tokens or your agents,
including autonomous AI agents;

(b) Your Content;

(c) your breach of these terms, the Acceptable Use Policy, a third-party
licence in sections 11 or 12, or the law.

16.2. We will tell you about the claim promptly, let you run the defence
if you wish, and not settle in a way that binds you without your
consent.

## 17. Export control and sanctions

17.1. The Service runs on infrastructure in the United States. United
States export and sanctions laws apply to it, as well as the laws of
[Operator's country] and of your own country.

17.2. You confirm that you, your organisation and anyone who controls it
are not on a sanctions or denied-party list that applies, and are not
located in, ordinarily resident in, or acting for anyone in a country or
region under comprehensive sanctions.

17.3. You will not use the Service from such a place, for such a person,
or to move software or technology in breach of export law.

17.4. We block access from those places and may screen customer names.
We may refuse or close an account to comply. The current list of blocked
countries and regions is published on our website at [link to list of
blocked countries]. We update it when the law changes.

## 18. Changes to these terms

18.1. We may change these terms. We post the new version with its date
and, for a change that matters, tell you by email or in the console at
least [DECISION T17: 14 / 30] days before it takes effect.

18.2. Changes needed for law, security or a new feature may take effect
at once.

18.3. If you do not agree, stop using the Service and close your account
before the change takes effect; section 7.9 applies. Using the Service
after that date means you accept the change.

## 19. Governing law and disputes

19.1. These terms are governed by the law of Türkiye. Disputes go to
the courts of Istanbul, Türkiye. [Note for legal review: a lawyer should
confirm that this choice of law and courts suits customers outside
Türkiye.]

19.2. Before any formal step, each of us will try for [30] days to
settle a dispute by writing to the other.

## 20. General

20.1. **Whole agreement.** These terms and the documents in 1.4 are the
whole agreement about the Service.

20.2. **If part fails.** If a court finds part of these terms invalid,
the rest stays in force.

20.3. **No waiver.** Not enforcing a term once does not give it up.

20.4. **Transfer.** You may not transfer this contract without our
consent. We may transfer it to a successor to the business, with notice
to you.

20.5. **Events beyond control.** Neither of us is liable for failure
caused by events beyond reasonable control, including failures of our
infrastructure provider.

20.6. **Notices.** We write to the email on your account. Write to us at
[contact email] or [registered address].

20.7. **Language.** [DECISION T19: whether the English text governs, or
a version in the language of [Operator's country].]

20.8. **Open source.** Nothing here limits your rights under the
Apache-2.0 licence to the Nulldevice source code.

## 21. Contact

[Operator legal name], [registered address]. General: [contact email].
Abuse reports: [abuse email]. Security reports: see the Security
Disclosure Policy.
