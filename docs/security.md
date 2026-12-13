# Security: sharing devices between people who do not trust each other

Status on 2026-12-12. An independent review read the code and the plans
with two attackers in mind: a hostile API user, and a hostile program
running inside a device. This file lists what it found, what was fixed,
and what must be true before strangers are let in.

**Today Nulldevice is safe for one person or team running their own
agents on their own machine. It is not yet safe to rent to strangers.**

## Found in the code

| # | Problem | State |
|---|---|---|
| 1 | One shared token: whoever holds it can list, enter and destroy every device | Fixed: an account and token per customer, every route checks ownership, with tests |
| 2 | Devices are containers sharing the host's kernel, started through the Docker socket | Reduced: all capabilities dropped except six. Open for strangers: needs virtual machines |
| 3 | A device could fill the host's disk, or use swap past its memory limit | Swap fixed. Disk limit available (`NULLDEVICE_DEVICE_DISK`) but off by default, because it needs a storage driver with quotas |
| 4 | A caller who hung up during create could leave a container nobody tracked | Fixed, with a test |
| 5 | A crash of the control plane, or a failed delete, left containers running for ever | Fixed: each device ends by itself after its lifetime, leftovers are swept at start, failed deletes are retried |
| 6 | Devices can reach each other, the host's network and the cloud metadata address | Devices are now on the driver's own network, where they cannot reach each other (tested). A container can still reach the host, the host's private network and a cloud metadata address until you run `scripts/device-firewall.sh` as root on the Docker host (after each boot): it drops traffic from the device network to the host itself, to private ranges and to 169.254.0.0/16. Tested: the host is closed to a device and the rules are removed cleanly; the private-range and metadata rules are checked for presence, not with real traffic. On a cloud machine also require IMDSv2 with hop limit 1. Devices that are EC2 instances do not have this gap |
| 7 | No rate limits; idle connections were held for ever | Idle timeout, a device limit per account, four commands at once per device, and per account 600 requests a minute and 32 open requests (both settable); beyond that the answer is 429 |
| 8 | A device could present an endless file and fill the caller's disk on download | Fixed: downloads are capped like uploads and spooled to disk, not memory |
| 9 | Error text written by programs inside the device was passed on as if the server said it | Fixed for file operations. Command output is, by nature, device text; the MCP tool descriptions now say to treat it as data |
| 10 | A device could print a Docker-looking error and make its own result disappear | Fixed: the server asks Docker, it does not read the text |
| 11 | The command time limit runs inside the device, where a hostile program could replace it | Fixed. The container driver adds a second limit from outside, 5 seconds after the first; guest-agent devices always enforced it from outside the command. A process a tenant keeps alive by cheating stays inside the device's own limits |
| 12 | Docker's error text (host details) was returned to callers | Fixed: logged, not returned |

Checked and found sound: token comparison, device ID randomness, no way to
inject options into the Docker command line, limits on command input,
output and upload size, fork bombs bounded by the process limit.

## Before strangers are let in

In order. Each is a gate, not a wish.

1. **Accounts.** Done in the open-source core: a token per customer,
   stored hashed; every route checks the device belongs to the caller; a
   device limit per customer; an audit log. Still needed: limits on request
   rate and outbound traffic, and an audit log that cannot be edited by
   whoever runs the server.
2. **A virtual machine per device, never a container.** No cloud
   credentials reachable from inside: no instance role, metadata service
   off or IMDSv2 with hop limit 1, a firewall group per device that allows
   no traffic between devices.
3. **Outbound traffic.** Deny private ranges, the metadata address and the
   control plane. Block mail ports. Cap bandwidth. Keep flow logs. Use a
   pool of outbound addresses so one abuser does not get the only address
   blocked everywhere.
4. **Abuse.** Prepaid balance and a verified payment before the expensive
   platforms. Alarms for sustained full CPU, known mining pools, port scans
   and connection floods. A switch that stops everything of one customer.
5. **Deletion.** Say exactly what is destroyed and when, and claim nothing
   that the cloud provider does not document.

## Apple hardware: one Mac, many customers in turn

What AWS documents about its Mac hosts (read 2026-12-12):
- Stopping or terminating the instance starts a scrub of the host: the
  internal disk is erased, NVRAM cleared, firmware updated. It takes up to
  50 minutes on Intel and up to about 4.5 hours on Apple silicon, and the
  host cannot be used meanwhile.
- A host is billed for at least 24 hours and runs one instance.
- "Replace root volume" resets a running Mac in minutes without the scrub,
  but AWS does not say that it clears the internal disk or NVRAM, so it
  must be assumed that it does not.

Two rules follow. First, ours: **one machine serves one customer at a
time**, on every platform. Second, Apple's licence (see `legal.md`): a Mac
may be leased only for at least 24 hours to one customer who has sole
control of it. Together:

1. **A customer reserves a whole Mac for a day or more.** Nobody else is
   on it during that time, in a virtual machine or otherwise.
2. **Between customers the Mac is wiped** by AWS's stop-and-scrub, and is
   not handed on until that has finished. A host whose wipe cannot be
   confirmed is taken out of service.
3. **The iOS Simulator is not a wall** (it runs as ordinary processes of
   the logged-in user), which is one more reason two customers never share
   a Mac.
4. **System Integrity Protection stays on.** Customers cannot ask for it
   to be changed.
5. **No Apple ID of ours, no keychain that outlives a reservation.**
   Customers sign with their own account.
6. **Network.** The Mac cannot reach other customers' machines, our
   control plane's private side, or the metadata address.

Other platforms:
- **Windows:** a fresh image per session; no remote desktop open to the
  internet.
- **Android emulator:** inside the customer's own virtual machine; its
  debugging ports are never exposed.

## Reporting a problem

Please open a private security advisory on GitHub rather than a public
issue.

## Review of the EC2 device path (2026-12-12)

A read-only review of the day's changes found seven problems; all are
fixed and tested.

| Finding | Fix |
|---|---|
| The control-plane role could launch any instance anywhere in the region, tag anything, and so terminate anything | Launch only into the device subnets and group with listed instance types; tag only at launch; terminate only instances with an installation tag |
| Extending an EC2 device charged for it but the machine still switched itself off at the old time | The driver moves the machine's timer; tested on a real instance |
| A tenant (root) could cancel the switch-off and keep a machine after a crash | Every minute the control plane removes machines it does not know; a failed sweep is now an error |
| A replaced guest agent could redirect the control plane to internal addresses | The control plane never follows redirects from an agent |
| An alive record older than a charge could cause a wrong refund | It counts only if written after the charge; one is written at start |
| A late cancel over MCP could swallow the id of a device that was created | Only a call that really stopped is left unanswered |
| An action named on the line after `uses:` passed the pin check | Rejected |

## The audit log

Every action on a device is one line in `audit.log` in the data
directory. Each line carries the hash of the line before it, so a changed
or removed line breaks the chain, wherever it is: in the middle, or at
the front. `nulldevice admin audit-verify` checks it and prints the
number of lines ever written and the hash of the last one (the head).

The current file is closed after 45 days or 64 MiB. Up to eight closed
files are kept; one is dropped when it was closed more than 45 days ago,
so no line is kept longer than 90 days. What is dropped is recorded
(`audit.base`), so the rest still verifies and a file deleted by hand
shows. A very busy account can still fill all nine files (about 576 MiB)
and so shorten how far back the log reaches.

Someone who can write the files can still cut lines off the end, or
replace everything including the record of what was dropped. That cannot
be seen from the files alone: copy the head somewhere else from time to
time and compare.

## Review of the limits and the HTTP connector (2026-12-12)

A second read-only review found seven problems; all are fixed, the first
four with tests.

| Finding | Fix |
|---|---|
| `/mcp` read up to 8 MiB from anyone who sent any bearer string | It sits behind the API's own token check and request limits, applied before the message is read |
| Charges made at the same moment could all pass the daily spending cap | The cap check and the charge are one step |
| A refund was counted by its own time, so an account could spend about twice the cap a day later | A refund counts with the charge it gives back |
| A caller that gave up during a create was left paying for a device it never heard of | The device is removed and the charge returned |
| Two writers could interleave the record of owed refunds | One writer at a time; a damaged record is reported |
| A failed extension refunded while holding the device's lock (a possible stall) | The refund waits until the lock is released |
| After a restart an estimate could be written before the exact owed amount | Devices with an owed amount get no estimate |

## AWS hardening (2026-12-12)

- The VPC's default security group has no rules, so an instance that
  lands in it by mistake can reach nothing.
- Reads and writes of the state and artifacts buckets are logged to a
  separate bucket and kept 90 days.
- Not done: network flow logs (the boundary does not allow creating them;
  asked of the owner in `OWNER-TODO.md`), and a bucket policy limiting the
  state bucket to Nulldevice roles (it would also lock out the account's
  own administrators, which is the owner's call).

## Third review (2026-12-13)

Fixed: the outside command time limit now fires before the server's own,
so a cheating device gets "timed out" and not an error; a Windows working
directory is accepted; a half-written audit line no longer breaks the
chain; a removed device network is made again, and one that lets
containers talk is refused; a failed audit rotation no longer drops
later lines; a timed-out command on Windows also stops the programs it
started; the operator's notes on credit are not shown to customers. The
Windows start-up script was changed where the review expected it to fail
on a real machine; it is still untested there. Open: the audit log's
older history can be cut from the front or rotated away early (issue
filed).

