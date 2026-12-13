# How comparable services solve the same problems

Read on 2026-12-12 from what each service publishes (documentation,
security pages, open-source code). Quotes came through a summarising
fetcher, so check the wording at the source before repeating it. "Not
stated" means the service does not say.

## What others do

**Isolation.** The services that rent machines to strangers put each
sandbox in its own virtual machine. E2B: one Firecracker microVM per
sandbox, with its own network namespace, and a small agent inside that
only the host node talks to (<https://github.com/e2b-dev/infra>). Vercel:
a Firecracker microVM "with a dedicated kernel", and it says plainly that
hosts still share physical hardware
(<https://vercel.com/docs/sandbox/concepts/security>). Cloudflare: a
microVM with its own kernel and network. Daytona defaults to containers,
with virtual machines as an option.

**Start-up speed.** Nobody boots a kernel per request. E2B restores from a
snapshot of a pre-booted template and loads memory on demand; others
publish resume times from tens of milliseconds to a few seconds.

**Network.** Modal blocks private, link-local and reserved ranges by
default and offers a switch for no network at all
(<https://modal.com/docs/guide/sandbox-networking>). Vercel offers
allow-all, deny-all and a domain allow-list that can be changed while the
sandbox runs (<https://vercel.com/docs/sandbox/concepts/firewall>). E2B
uses per-sandbox firewall rules. Controls for mail ports, mining and
scanning: not stated by anyone.

**Lifetime and billing.** A default lifetime of about five minutes and a
cap of about a day are common (E2B, Vercel, Modal). Several pause idle
sandboxes and bill by the second or minute; Fly's Sprites are "free when
idle". Deletion guarantees: not stated by anyone.

**What agents get.** Run a command (waiting, or in the background with
streamed output), kill it, read and write files, a URL for a port. Public
URLs are private by default at Fly; at E2B they are open to anyone who has
the URL.

**Secrets.** The strongest pattern keeps credentials out of the sandbox
entirely: a proxy at the network edge adds them to outgoing requests
(Vercel, Cloudflare, Fly). GitHub warns that redacting secrets from logs
"is not guaranteed" and recommends short-lived tokens.

**Windows.** GitHub runs Windows virtual machines; Daytona offers a
Windows runtime in a virtual machine. Nobody publishes a licensing model.

**Android.** AWS Device Farm and BrowserStack use real devices and reset
them between sessions; Device Farm warns that data can persist. GitHub
supports the emulator with hardware acceleration on Linux runners.

**macOS.** AWS: bare metal, one instance per host, 24-hour minimum, a wipe
on stop. MacStadium Orka: at most two virtual machines per host. GitHub
and Cirrus: a single-use virtual machine per job. NoMac: a virtual machine
per session, deleted on stop, one-minute minimum; it does not say how that
meets Apple's 24-hour lease rule. See `legal.md`.

**Openness.** E2B, Modal, Vercel and BrowserStack hold SOC 2 reports.
NoMac says it does not hold one yet. E2B publishes its sub-processors and
data locations.

## What Nulldevice adopts, in order

1. One virtual machine per device (Firecracker), with its own network
   namespace and firewall rules, and a guest agent only the host reaches.
   This is also our own rule: one machine, one customer.
2. Devices restored from a snapshot of a prepared image, not booted cold.
3. Private, link-local and metadata addresses blocked by default; mail
   ports blocked.
4. Outbound modes: everything, nothing, or a list, changeable while the
   device runs.
5. Credentials added by a proxy outside the device, so they never enter it.
6. A short default lifetime and a hard cap; pause when idle.
7. File and command traffic that goes to the host node, not through the
   control plane.
8. Port URLs that need a token unless the customer opens them.
9. A plain security page: what is shared, who our sub-processors are,
   where data lives, and that there is no SOC 2 report yet.

Already in place: background commands, working directory and environment,
extend, a default lifetime and cap, safe retries of create, a ledger.
