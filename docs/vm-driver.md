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

## The EC2 design (working)

Each Linux device is one EC2 instance in the private subnets. Turn it on
with `NULLDEVICE_LINUX_DRIVER=ec2` (settings are listed in
`nulldevice help`). Proven end to end by `scripts/e2e-ec2.sh`
(`docs/evidence/08-ec2-devices-e2e.txt`).

- **Launch.** `RunInstances` with `Project=nulldevice` tags on the
  instance, its volume and its network interface, a tenant tag, and the
  instance set to terminate when it shuts itself down.
- **The agent gets in** through user data: the instance downloads the
  agent binary from the artifacts bucket through a link that works for 15
  minutes, checks its checksum, and starts it with a token made for this
  device. The token is in user data, which the tenant can read from
  inside; that is acceptable because the token only commands the machine
  the tenant is already on.
- **No credentials inside.** No role on device instances; metadata
  service version 2 only, hop limit 1. Tested: a device gets no AWS
  credentials.
- **Network.** Devices share one security group: inbound only from the
  control plane's group on the agent port, nothing between devices,
  outbound only web, DNS and time. Tested: one device cannot reach
  another; mail ports are closed.
- **End of life.** Terminated on destroy. As a backstop the instance
  switches itself off a few minutes after its lifetime, and the control
  plane sweeps its own leftovers at start.
- **The control plane** runs on an instance inside the network with the
  role `nulldevice-dev-control`: launch, tag and terminate instances, read
  the agent binary. It cannot pass a role to a device.
- **No SDK.** EC2 and S3 calls are signed by hand (Signature Version 4).

**The test runs on an instance**, because nothing in the network accepts
connections from the internet. The runner uploads its log to the bucket
and switches itself off. Cost: cents per run.

**Left to do:** start-up is a cold boot (about a minute); a prepared
image with the agent built in comes next. A permanent control-plane
instance with a public entry point is not set up yet.

## Windows (written, not yet run on a real machine)

`NULLDEVICE_WINDOWS_DRIVER=ec2` adds Windows devices: one instance of
Amazon's licence-included Windows Server 2022 image per device, the same
guest agent built for Windows, started by a PowerShell start-up script
from a scheduled task. Files take Windows paths (`C:\work\out.txt`).

Status: the start-up script, the path rules and the wiring have unit
tests, and the agent builds for Windows. **It has not been run on a real
Windows instance.** Two things are needed first, both the owner's call:
add `t3.medium` and `t3.large` to `device_instance_types` in
`infra/dev/variables.tf` and apply (this widens what the control-plane
role may launch), then run `E2E_WINDOWS=1 scripts/e2e-ec2.sh` (a Windows
instance for about ten minutes: cents). Known gap: when a command is
stopped at its time limit on Windows, programs it started are not
stopped with it yet.

## The other platforms

| Platform | Machine | Blocked on |
|---|---|---|
| Windows | Windows Server instance, licence included; the same agent, as a service; no Remote Desktop | The EC2 provisioner; a Windows image with the agent |
| Android | Cuttlefish (open-source Android virtual device) on an Intel instance with nested virtualisation, 2 to 4 USD a day; see `android.md` | The EC2 provisioner; an image with Cuttlefish and the agent |
| macOS, iOS Simulator | A Mac the customer brings (no cost to us), or a whole Mac host leased to one customer for at least 24 hours | Bring-your-own: a provisioner that drives the customer's Mac. Our own hosts: about 30 USD a day each, which needs the owner's yes |
