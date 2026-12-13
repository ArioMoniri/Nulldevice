# Android devices without expensive hosts

Research on 2026-12-12 from current AWS, Android and project pages.
Nothing here has been tried on an instance yet. Prices are us-east-2
on-demand, from AWS's price feed of 2026-12-11; disk and traffic are extra.

## The finding that changes the plan

Ordinary (non-metal) EC2 instances can now run virtual machines inside
them. AWS launched nested virtualisation in February 2026 for recent Intel
families (C7i, C8i, M7i, M8i, R8i and their "flex" variants, among
others), in all commercial regions, at no extra charge. It is switched on
at launch with the CPU option `NestedVirtualization=enabled`. AWS names
Android emulators as a use.
(<https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/amazon-ec2-nested-virtualization.html>)

So an Android device no longer needs a bare-metal host. The cheapest
suitable instances cost 2 to 4 USD a day while running, which is under
the 5 USD a day that needs the owner's yes:

| Instance | Memory | Per hour | Per day |
|---|---|---|---|
| c7i-flex.large | 4 GiB | 0.085 USD | 2.03 USD |
| m7i-flex.large | 8 GiB | 0.096 USD | 2.30 USD |
| c7i-flex.xlarge | 8 GiB | 0.170 USD | 4.07 USD |

The same feature makes small virtual machines (Firecracker) possible on
ordinary instances, which matters for Linux devices later
(`prior-art.md`). Arm (Graviton) instances do not have it.

## The options

| Option | Works on ordinary instances | Notes |
|---|---|---|
| **Cuttlefish**, Android's own virtual device, on an Intel instance with nested virtualisation | Yes (new) | Built from open-source Android, Apache-2.0. A real virtual machine, so isolation is strong. Maintained by Google |
| **redroid**, Android in a container, on an Arm instance | Yes | Apache-2.0, open-source Android without Google's apps. Arm apps run natively. Needs a privileged container and a kernel module, so one customer per instance is mandatory. About 3.50 USD a day on c7g.xlarge |
| Google's SDK emulator | Yes, with nested virtualisation | Its licence allows use "solely to develop applications" and forbids redistribution; hosting it for others is not clearly allowed. Only after legal review |
| Emulator without acceleration | Yes | About eight times slower; not usable |
| Real devices (AWS Device Farm) | n/a | 0.17 USD per device-minute; a benchmark, not a base |

## What we build first

**Cuttlefish on an Intel instance with nested virtualisation**, behind the
machine-device driver that already exists (`vm-driver.md`): one instance
per customer, the guest agent on the host instance, and the agent drives
the Android device through `adb` on the loopback address only. Customers
never get raw `adb` from outside. Tools for agents: install an app, run a
shell command, take a screenshot, tap and type.

Why Cuttlefish before redroid: it is a virtual machine rather than a
privileged container, it comes from the Android project itself, and its
images are plain open-source builds with no licence question. redroid is
the fallback if Cuttlefish proves too slow or too heavy on these
instances.

## Risks

1. Not tested: start-up time and speed of Cuttlefish under nested
   virtualisation on a flex instance are unknown.
2. Apps built only for Arm may not run on an Intel virtual device.
3. No Google Play services: apps that need them will not work, and apps
   may detect the environment.
4. Each instance is under the daily limit, but a fleet is not; total spend
   needs its own cap.
5. The boundary allows launching instances but the CPU option and any new
   call it needs have not been tried against it.
