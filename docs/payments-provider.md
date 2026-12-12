# Which payments provider, and what to ask it first

Research on 2026-12-12 from each provider's published pages. Pages were
read through a summarising tool, so re-read the two Polar lines quoted
below before relying on them. Not legal advice.

## Polar (the current plan)

Source: <https://polar.sh/docs/merchant-of-record/acceptable-use>

- **Restricted** (reviewed more closely, may be refused): "VPN, VPS & VDS
  services".
- **Prohibited:** "API and IP cloaking services", and under trading and
  financial services, "services facilitating transactions, investments, or
  balances for customers". The context is brokerage and crypto, but
  "balances for customers" deserves an explicit question, because we sell
  prepaid credit.
- Hosting, compute, stored value, top-ups: not mentioned either way.
- Polar has its own prepaid-credit feature. Unused credit expires unless
  rollover is switched on, and Polar does not stop usage when a balance
  runs out; that is our job (our ledger already does it).
- Polar may refund an order by itself to prevent a chargeback, whatever
  our policy says. Payment fees are not returned on a refund.
- Fees: 5 percent plus 50 cents, plus 1.5 percent for non-US cards. A
  10 USD top-up on a non-US card costs about 1.15 USD in fees, so small
  top-ups are expensive. Disputes cost 15 USD each, win or lose.
- Payouts to Türkiye are supported. New sales are held 7 days.
- The account review needs a product, a checkout, identity verification, a
  payout account, a product description, a reachable website and a
  verified support email. Chargebacks must stay under 0.4 percent.
- One near-identical business is already on Polar: a per-minute cloud Mac
  service that sells prepaid credit and limits use to software
  development.

What helps: a working product, "development and testing" wording, a
published acceptable-use policy, no public addresses for customers. What
hurts: the words VPS, hosting, remote desktop, proxy, wallet.

## The alternatives

| Provider | Compute or hosting | Prepaid credit | Sellers in Türkiye |
|---|---|---|---|
| Creem | VPN and proxy networks prohibited; hosting not mentioned | **Allowed** (reviewed): credit "that can only be spent within your own product" | Supported |
| Paddle | VPN and proxies restricted | **Prohibited**: "virtual currency or stored value, including ... store credit" | Not on the unsupported list |
| Dodo | **Restricted**: names "cloud compute credits" | Stored value barred | Not verified |
| Lemon Squeezy | Not mentioned | Not mentioned | Closing to new sign-ups; shuts down in 2027 |
| Stripe directly | n/a | n/a | Not available to Turkish companies; would need a US company |

## Recommendation

1. **Stay with Polar, and ask before submitting the review** (message
   below). It supports Türkiye, has credits built in, and already hosts a
   comparable business.
2. **Creem as the fallback.** It is the only one that says in writing that
   closed-loop prepaid balances are allowed, and it supports Türkiye. Ask
   it the same compute question.
3. Not Paddle (stored value prohibited), not Dodo (compute credits
   restricted), not Lemon Squeezy (closing).

Also: prefer larger top-ups (20 USD and up) because of the fixed fee, and
state plainly that unused credit is refundable.

## Message to send to Polar before the account review

The owner sends this; the agent does not contact Polar. Fill in the
square brackets.

> Subject: Pre-review question: prepaid credit for development sandboxes
>
> Hello,
>
> Before submitting our account review, we would like written confirmation
> that our business fits your acceptable use policy.
>
> [Company], registered in Türkiye, runs [Product]: short-lived cloud
> machines that customers' AI agents use to build and test software.
> Machines are billed per minute and deleted after each session. The core
> is open source.
>
> It is not a VPN, a proxy or IP cloaking service, or general-purpose VPS
> hosting. Customers get no public IP address and cannot host services.
> Controls: outbound mail ports blocked, private networks unreachable,
> per-account limits, audit log, published acceptable-use policy.
>
> Products: one-time credit top-ups of 10, 20, 50 and 100 USD. Credit is
> closed-loop: spendable only on our service, non-transferable, not
> redeemable for cash, and refundable on request while unused.
>
> Expected volume: about [N] orders and [X] USD per month at launch,
> average order [Y] USD.
>
> Questions:
> 1. Is this category acceptable, given "VPN, VPS & VDS services" is
>    restricted?
> 2. Are prepaid closed-loop credits acceptable, given the "balances for
>    customers" wording?
> 3. Should we use Meter Credits, or may we sell one-time products and
>    keep our own ledger?
> 4. What do you need on our website before review (terms, privacy
>    policy, refund policy, anything else)?
> 5. Any reserve or extended hold for this category?
>
> Website: [URL]. Support: [email].
>
> Thank you,
> [Name], [Role]

Note that two of the controls named in the message (mail ports blocked,
private networks unreachable) belong to the machine-per-device design and
are not in place for the container driver. Send the message when they are,
or reword it.
