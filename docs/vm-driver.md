# Devices as whole machines: design and status

Status on 2026-12-12: the guest agent and driver are built and tested. The
EC2 provisioner launches and terminates real instances under the boundary.
Not done yet: getting the agent onto the instance, and the end-to-end test
that runs on an instance.

## The rule this implements

One device is one machine, and one machine serves one customer until it is
destroyed or wiped. This holds for Linux, Windows, Android and macOS.

## What exists

**The guest agent** (`nulldevice agent`, package `internal/agent`). A
small HTTP server that runs inside the machine and does three things for
the control plane: run a command, write a file, read a file. It accepts
only the device's own token. It enforces the command time limit itself,
from outside the command, and kills the whole process family, so a
program inside cannot dodge the limit the way it can with the container
driver. The same binary builds for Linux, Windows and macOS.

**The remote driver** (`driver/remote`). It implements the driver contract
by talking to a guest agent. It does not know where machines come from: a
*provisioner* supplies them and takes them back. A machine whose agent
never answers is released, not leaked. Tests run the agent in-process.

So each further platform needs only a provisioner and a machine image with
the agent in it.

**The EC2 provisioner** (`driver/remote/ec2`) and a small AWS client
written against the standard library (`internal/awsapi`, request signing
checked against AWS's documented example). One real instance was launched
and terminated through it (`docs/evidence/07-ec2-live-launch.txt`). The
devices security group exists: nothing inbound, outbound only web, DNS and
time.

## The EC2 design, and what is left of it

Each device is one EC2 instance in the private subnets that already exist.

- **Launch.** `RunInstances` with `Project=nulldevice` tags on the
  instance, its volume and its network interface (the boundary refuses a
  launch that leaves any of them untagged), a `Tenant` tag, and the
  instance set to terminate when it shuts itself down.
- **The agent gets in** through user data: fetch the agent binary from the
  Nulldevice bucket, check its checksum, start it with a token made for
  this device. The token is in user data, which the tenant can read from
  inside; that is acceptable because the token only lets you command the
  machine you are already on.
- **No credentials inside.** No instance role on device instances.
  Metadata service: version 2 only, hop limit 1.
- **Network.** One security group per device: inbound only from the
  control plane on the agent port, nothing between devices. Outbound to
  the internet through the NAT gateway; the route table has no path to
  other private ranges. Mail ports blocked in the group.
- **End of life.** The instance is terminated on destroy. As a backstop it
  shuts itself down a little after its lifetime, like the containers do,
  and the control plane sweeps instances tagged for its installation at
  start.
- **No SDK.** The EC2 calls are few; they are signed by hand (Signature
  Version 4) to keep the binary free of dependencies.

**Where the control plane runs.** Device instances have no public address,
so the control plane must be inside the same network. It becomes one small
instance of its own (the first resource that makes this a hosted service).

**How it will be tested from outside.** Nothing in the network accepts
connections from the internet, by design. The end-to-end test therefore
runs *on* an instance: it starts a control plane, drives a real device
through it, writes the result to the Nulldevice bucket and switches itself
off. The result is read from the bucket.

**Cost.** Small instances for minutes at a time: cents per test run, well
under the 5 USD a day that needs the owner's yes. Start-up will be slow at
first (a cold boot is tens of seconds); restoring from a prepared image
comes after it works (see `prior-art.md`).

**What may need the owner.** The boundary is an allow-list. If a call the
provisioner needs turns out to be missing, the agent reports the exact
action and the owner adds it.

## The other platforms

| Platform | Machine | Blocked on |
|---|---|---|
| Windows | Windows Server instance, licence included; the same agent, as a service; no Remote Desktop | The EC2 provisioner; a Windows image with the agent |
| Android | Cuttlefish (open-source Android virtual device) on an Intel instance with nested virtualisation, 2 to 4 USD a day; see `android.md` | The EC2 provisioner; an image with Cuttlefish and the agent |
| macOS, iOS Simulator | A Mac the customer brings (no cost to us), or a whole Mac host leased to one customer for at least 24 hours | Bring-your-own: a provisioner that drives the customer's Mac. Our own hosts: about 30 USD a day each, which needs the owner's yes |
