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
| 1 | One shared token: whoever holds it can list, enter and destroy every device | Open. Needs accounts (Phase 2) |
| 2 | Devices are containers sharing the host's kernel, started through the Docker socket | Reduced: all capabilities dropped except six. Open for strangers: needs virtual machines |
| 3 | A device could fill the host's disk, or use swap past its memory limit | Swap fixed. Disk limit available (`NULLDEVICE_DEVICE_DISK`) but off by default, because it needs a storage driver with quotas |
| 4 | A caller who hung up during create could leave a container nobody tracked | Fixed, with a test |
| 5 | A crash of the control plane, or a failed delete, left containers running for ever | Fixed: each device ends by itself after its lifetime, leftovers are swept at start, failed deletes are retried |
| 6 | Devices can reach each other, the host's network and the cloud metadata address | Open by default. Set `NULLDEVICE_DEVICE_NETWORK` to an isolated network; on a cloud machine also block 169.254.0.0/16 and private ranges for containers and require IMDSv2 with hop limit 1 |
| 7 | No rate limits; idle connections were held for ever | Idle timeout fixed. Per-account limits come with accounts |
| 8 | A device could present an endless file and fill the caller's disk on download | Fixed: downloads are capped like uploads |
| 9 | Error text written by programs inside the device was passed on as if the server said it | Fixed for file operations. Command output is, by nature, device text; the MCP tool descriptions now say to treat it as data |
| 10 | A device could print a Docker-looking error and make its own result disappear | Fixed: the server asks Docker, it does not read the text |
| 11 | The command time limit runs inside the device, where a hostile program could replace it | Open. Bounded by the device's lifetime |
| 12 | Docker's error text (host details) was returned to callers | Fixed: logged, not returned |

Checked and found sound: token comparison, device ID randomness, no way to
inject options into the Docker command line, limits on command input,
output and upload size, fork bombs bounded by the process limit.

## Before strangers are let in

In order. Each is a gate, not a wish.

1. **Accounts.** A token per customer, stored hashed; every route checks
   the device belongs to the caller; limits per customer on devices,
   parallel commands, minutes and outbound traffic; an audit log that
   cannot be edited.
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

A scrub of hours between customers is unusable for sessions of minutes, so
the customer must never get the Mac itself:

1. **Each session gets a fresh macOS virtual machine** on the host, cloned
   from a clean image and deleted when the session ends. The host stays
   under our control only. Apple's licence is reported to allow two macOS
   virtual machines per Mac (we have not read the current licence text;
   this must be checked before launch).
2. **The iOS Simulator is not a wall.** It runs as ordinary processes of
   the logged-in user. It therefore runs inside the customer's own virtual
   machine; two customers never share one macOS user.
3. **Host hygiene.** Replace the root volume on a schedule; do the full
   stop and scrub before a host is released and after anything suspicious.
   A host whose clean-up cannot be confirmed is taken out of service.
4. **System Integrity Protection stays on.** Customers cannot ask for it
   to be changed.
5. **No Apple ID, no iCloud, no keychain that outlives a session.**
   Signing keys are handed in per session and die with the virtual machine.
6. **Network.** The virtual machine cannot reach the host, other virtual
   machines, or the metadata address.

Other platforms:
- **Windows:** a fresh image per session; no remote desktop open to the
  internet.
- **Android emulator:** inside the customer's own virtual machine; its
  debugging ports are never exposed.

## Reporting a problem

Please open a private security advisory on GitHub rather than a public
issue.
