# Legal constraints (research notes, not legal advice)

Status on 2026-12-12. Two reviews read the current licence texts and
provider terms. This is research for a lawyer to check, not legal advice.
Sources were fetched that day unless marked otherwise.

## The big one: macOS and the iOS Simulator cannot be rented by the minute to changing customers

Apple's macOS licence (section 3, "Leasing for Permitted Developer
Services", <https://www.apple.com/legal/sla/>) allows leasing a Mac to a
third party only if, among other things:

- each lease lasts **at least 24 consecutive hours**;
- during it the customer has **sole and exclusive use and control** of the
  software and the Mac it runs on; the provider may only give
  administrative support;
- the use is a "Permitted Developer Service": continuous integration,
  building from source, automated testing and the developer tools for
  those. General computing or remote desktop for third parties is not;
- the customer agrees to the macOS licence (and Xcode's, if preinstalled);
- the provider **notifies Apple in advance**.

The same licence allows at most two virtual machines per Mac, for
development and testing, and says they may not be used for "service
bureau, time-sharing, terminal sharing" unless section 3 allows it. A
lessor may run only one virtual machine, as a provisioning tool. AWS's own
24-hour minimum for Mac hosts exists "to comply with the Apple macOS
Software License Agreement", and AWS passes the licence through to us.

So the plan "a fresh virtual machine per session, next customer a few
minutes later" does not fit the licence on a plain reading. What does fit:

- **One customer gets one whole Mac for at least 24 hours.** Inside that
  time they can start and stop as many sessions as they like. Billing may
  still be by the minute of the reservation; the licence regulates the
  lease, not the price.
- The Mac goes to nobody else until the 24 hours are over **and** it has
  been wiped.
- Product and terms say "development, build and test", never "remote Mac".
- The customer accepts Apple's macOS and Xcode terms before first use, and
  we keep the record.
- No Apple ID of ours on the machines; customers sign with their own.
- Apple is notified before launch.

Not settled, and needing Apple's written answer or a lawyer:
- whether one customer's 24-hour lease may contain many short sessions
  that are each billed by the minute of use;
- whether an autonomous agent's work counts as software development;
- whether images with Xcode and simulators preinstalled are allowed
  (Xcode's own licence forbids renting or hosting it);
- on what basis other per-minute Mac services operate;
- Tart, the common tool for macOS virtual machines, now has a licence that
  forbids use in a competing commercial service.

How one competitor presents it (NoMac, public pages read 2026-12-12): a
macOS virtual machine per session from a shared pool of Macs, deleted on
stop, billed by the minute with a one-minute minimum and "No 24-hour
minimum"; iOS Simulators on Macs shared by several customers at once, each
under its own unprivileged macOS user. Its terms limit use to software
development and bind customers to Apple's macOS and Xcode licences. Its
pages do not mention the 24-hour lease rule, the two-virtual-machine limit
or any agreement with Apple, so they do not show how the model fits the
licence. That others do it is not evidence that it is allowed. What is
worth copying regardless: terms that restrict use to development and pass
Apple's licences down, no public address and no machine-to-machine reach,
signing keys kept server-side and never copied to a machine, a persistent
encrypted drive separate from the throwaway machine.

This changes the business model for the two Apple platforms: minimum
purchase is a day of one Mac (about 30 USD of host cost for the cheapest
current type), not a minute.

## Apple platforms: the structures that could work, ranked

A second review re-read the current texts (macOS licence, Xcode and Apple
SDKs agreement, Developer Program agreement) and compared every structure
we could think of. Strongest first. "Text" means the licence says it;
"inference" means it is our reading.

**1. A whole Mac leased to one customer for 24 hours or more, with any
pricing we like.** Text: this is exactly what section 3 allows, and the
licence says nothing about price. AWS itself bills Mac hosts "per second
with a 24-hour minimum allocation period to comply with the Apple macOS
Software License Agreement". So a customer can be *charged* per minute of
use while the Mac stays theirs alone for the full day; we carry the idle
hours. It breaks the moment a Mac is handed to someone else inside 24
hours. Risk: low.

The iOS Simulator fits inside this: the Simulator runs on the Mac that is
leased to that one customer, so nobody shares it.

**2. The customer brings the Mac.** Their own hardware, or a Mac host in
their own AWS account that our software merely drives through a role they
grant and can revoke. Then the customer is Apple's licensee and AWS's
customer, and we supply software, not Apple software. Nothing in Apple's
texts targets orchestration tools, and AWS's agreement expects customers
to let contractors act for them. Risk: low. The customer still pays AWS
for the day.

**3. Apple's written permission.** The newest macOS licence adds "except
as otherwise provided in writing ... by an authorized representative of
Apple" to both the leasing and the virtual-machine clauses, so Apple
contemplates exceptions. Ask through
<https://developer.apple.com/contact/macos-license/>. No public example of
one being granted was found.

**4. A managed service: customers send jobs, we run them on our Macs.**
GitHub's terms say "You appoint GitHub as your authorized developer with
respect to Apple software"; AWS Device Farm and Sauce Labs use similar
words for real devices. No Apple text creates this right; it rests on
practice. Inference: sending a job and getting results back looks like a
service, but a shell where the customer chooses every command looks like
"use and control" and "terminal sharing", which the licence restricts. An
interactive agent sits on the wrong side of that line. Risk: real.

**5. Simulator only, by API, on shared Macs.** The customer never touches
macOS. Several services do this. Inference: it weakens the "lease"
argument but runs straight into the Xcode agreement, which forbids hosting
its software (the Simulator is part of it) for others. Risk: real.

It makes no legal difference that the user is an AI agent: the customer is
the lessee and the agent is their tool. Coding, building and testing fit
"Permitted Developer Services"; general computer use does not. The Turkish
text of the licence has the same 24-hour rule.

### What we do

- **Launch with 1 and 2.** Reserve-a-Mac (leased for at least 24 hours,
  billed by use) on our hosts, and bring-your-own-Mac for anyone who
  prefers to hold the lease themselves.
- **Ask Apple** the questions below. Add 4 or 5 only if Apple says yes.

Rules the product must keep for structure 1: one customer per Mac for 24
hours from first allocation; wipe before the next customer; no virtual
machines of different customers on one Mac; the customer accepts Apple's
macOS and Xcode terms before first use and we log it; Apple is notified
before launch; development, build and test use only; one remote-desktop
connection at most.

For structure 2: the role lives in the customer's account and they can
revoke it; we never allocate their hosts in our account; no pooling across
customers.

### Questions to send to Apple

1. Does section 3 apply where customers submit build and test jobs but get
   no shell on the Mac?
2. Is such a job service a "service bureau" under section 2I?
3. Is an AI agent's shell session treated differently from a CI job?
4. May one customer run many short sessions inside one 24-hour lease,
   billed per minute of use?
5. May Simulator operations be offered by API to third parties under the
   Xcode agreement?
6. Will Apple grant written permission for leases shorter than 24 hours,
   or for virtual machines of several customers on one Mac, and on what
   terms?
7. If a customer leases the Mac in their own cloud account and uses our
   software to drive it, is any notice needed from us?

## Windows

- Desktop Windows 10/11 cannot be rented out this way. AWS sells no client
  licences for it.
- Bringing our own Windows licences to host for third parties is barred by
  Microsoft's product terms.
- The compliant route is **Windows Server on EC2 with the licence
  included**, one customer per instance. AWS's terms forbid reselling
  several instances by nesting or containers.
- Remote Desktop: two connections, "for admin purposes only". Agent access
  should go over SSH or our own agent. Whether an agent's desktop session
  counts as admin use is a question for a Microsoft licensing specialist.

## Android emulator

- The Android SDK licence allows use "solely to develop applications" and
  forbids redistribution. Use **AOSP images** (ideally built by us).
- Do not ship images with Google APIs or the Play Store.

## Linux

Running GPL software as a service creates no source obligation. Handing a
customer a downloadable image is distribution and does. Use official
distribution images.

## What the operator owes for what customers do

- AWS's acceptable use policy binds us for what we "facilitate or allow
  others" to do. Our own policy must mirror it: no attacks or scanning, no
  spam, no mining, no proxy resale, no illegal content, no sanctions
  evasion; suspension without notice.
- An abuse mailbox with stated response times, and a repeat-offender rule.
- EU Digital Services Act: we are likely a hosting provider. Contact
  points, notice-and-action and statements of reasons apply at any size,
  and a provider outside the EU needs a legal representative in it.
- Sanctions and export control: the service runs on US infrastructure.
  Block the comprehensively sanctioned countries and regions and screen
  customer names. Ask Polar what it screens.

## Privacy

- We are controller for account, billing and security-log data, and
  processor for whatever customers put on devices.
- Needed: a data processing agreement with a list of sub-processors (AWS,
  Polar), standard contractual clauses for EU and UK customers (no EU
  adequacy decision covers Türkiye), EU and UK representatives.
- Türkiye's KVKK transfer rules changed in 2024; details not confirmed
  from primary sources.
- The audit log may hold personal data and secrets. It records the program
  name of each command, not its arguments. Keep it short (30 to 90 days),
  encrypted and access-limited, and say so.

## Payments and credit

- Polar, as merchant of record, handles sales tax and VAT. Service
  delivery, consumer terms, our own tax and the credit we owe stay with us.
- **Polar lists "VPN, VPS & VDS services" as restricted.** Get its written
  acceptance of this business before building on it.
- Prepaid credit that can only be spent with us and cannot be transferred
  or cashed out is generally outside e-money rules; confirm, because Polar
  sells it and we redeem it. Use a long expiry and refund unused credit
  when an account closes.
- EU and UK consumers have 14 days to withdraw. Get an express request to
  start at once, or sell to businesses only.

## Documents needed before launch

Terms of service (including: anything done through an account, its keys or
its agents, including autonomous AI agents, is the account holder's
action), acceptable use policy, privacy policy, data processing agreement,
refund and credit policy, a "no service level" statement with warranty
disclaimer and liability cap, a security disclosure policy, an abuse and
DSA contact, a DMCA agent. In this repository: NOTICE, a trademark note, a
contributor sign-off rule (DCO), a third-party licence inventory.

## Questions for lawyers

- Apple licensing (US): any lawful short-lease model for macOS.
- Microsoft licensing: admin-only Remote Desktop and agents.
- US: sanctions and export screening duties, DMCA.
- EU and UK: DSA status and representative, withdrawal, e-money exclusion
  with a merchant of record in between.
- Türkiye: KVKK transfers and registration, payment services law, hosting
  provider status, tax on merchant-of-record payouts.
