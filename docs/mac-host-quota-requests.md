# Mac Dedicated Host quotas: current values and drafted requests

Status: **submitted 2026-12-12.** All six requests (mac-m4 and mac2-m2 to 6
in us-east-2, us-west-2 and us-east-1) have a support case open with AWS.
No hosts were allocated. Request IDs are kept out of this repository.

## Current quotas (read 2026-12-11, Service Quotas, service `ec2`)

"Running Dedicated <family> Hosts", per region. All are adjustable.

| Family | Quota code | us-east-2 | us-west-2 | us-east-1 | On-demand host price |
|---|---|---|---|---|---|
| mac2 (M1) | L-5D8DADF5 | 2 | 2 | 2 | 0.650 USD/h (15.60/day) |
| mac2-m2 | L-B90B5B66 | 2 | 2 | 2 | 0.878 USD/h (21.07/day) |
| mac2-m2pro | L-14F120D1 | 2 | 2 | 2 | 1.560 USD/h (37.44/day) |
| mac-m4 | L-2CBA8B92 | 2 | 2 | 2 | 1.230 USD/h (29.52/day) |
| mac-m4pro | L-6919FC30 | 2 | 2 | 2 | 1.970 USD/h (47.28/day) |
| mac1 (Intel) | L-A8448DC5 | 1 | 1 | 1 | 1.083 USD/h (25.99/day) |
| mac2-m1ultra | L-AE4D744C | not offered | 2 | 2 | 5.00 USD/h |
| mac-m4max | L-D82CB68A | not offered | 2 | 2 | 6.25 USD/h |
| mac-m3ultra | L-7108A7B5 | not offered | 2 | 2 | 12.50 USD/h |

Prices are from the AWS Price List API on the same day and are the same in
all three regions. A Mac host is billed for at least 24 hours once
allocated, so the smallest possible charge for one mac-m4 host is 29.52 USD.

## What this means

The default of 2 hosts per family per region is enough to build and test
the macOS and iOS Simulator drivers (Phase 3). It is not enough to launch:
each host runs one macOS guest at a time and needs a scrub of up to a few
hours between tenants, so capacity is roughly hosts x 1.

A quota increase costs nothing by itself. It only allows more hosts to be
allocated later, and each allocation is a separate ask-first step.

## Drafted requests

Proposed: raise **mac-m4** and **mac2-m2** to 6 in each region (18 hosts of
each family in total). mac-m4 is the current generation; mac2-m2 is the
cheaper fallback when mac-m4 capacity is short. Change the numbers if the
launch estimate differs.

```sh
# mac-m4 -> 6
for region in us-east-2 us-west-2 us-east-1; do
  aws service-quotas request-service-quota-increase --region "$region" \
    --service-code ec2 --quota-code L-2CBA8B92 --desired-value 6
done

# mac2-m2 -> 6
for region in us-east-2 us-west-2 us-east-1; do
  aws service-quotas request-service-quota-increase --region "$region" \
    --service-code ec2 --quota-code L-B90B5B66 --desired-value 6
done
```

Text for the case, if AWS asks for a justification:

> We run a service that gives short-lived macOS and iOS Simulator machines
> to automated build and test agents. Each tenant session uses one
> dedicated Mac host, and hosts are scrubbed between tenants, so we need
> several hosts per region to serve concurrent sessions. We request 6
> running mac-m4 and 6 running mac2-m2 Dedicated Hosts in this region. We
> will ramp up gradually and release hosts we do not use.

- Cost: none for the request.
- Check progress: `aws service-quotas list-requested-service-quota-change-history --service-code ec2 --region <region>`
- Undo: a pending request can be withdrawn by closing its support case; an
  approved higher quota costs nothing and can be left alone.
