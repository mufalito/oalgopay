# OalgoPay Integration Examples

Self-contained, zero-dependency examples showing how to integrate OalgoPay into stores, backends, and static pages.

| Example | What it demonstrates |
|---|---|
| [`curl/quickstart.sh`](curl/quickstart.sh) | Create an invoice, create a reusable payment link, send an idempotent payout, and mint a wallet sign-in challenge |
| [`html-widget/index.html`](html-widget/index.html) | Embed modal BNT checkout on any webpage with `widget.js` (`data-oalgopay-link`, `OalgoPay.open`, `onPaid` callback) |
| [`node/shop-and-webhook.mjs`](node/shop-and-webhook.mjs) | Node.js store server: create checkout invoices + verify HMAC-SHA256 `X-OalgoPay-Signature` webhooks with `event_id` dedupe |
| [`go/main.go`](go/main.go) | Go stdlib integration: create invoices, verify signed webhooks, and send retry-safe idempotent payouts |
| [`python/shop_and_payouts.py`](python/shop_and_payouts.py) | Python stdlib integration: create invoices, verify signed webhooks, send idempotent payouts, and verify wallet sign-in |

## Webhook Verification Contract

Every outbound webhook includes:

- `X-OalgoPay-Event`: `payment.seen` | `invoice.confirmed` | `invoice.expired` | `invoice.updated` | `webhook.test`
- `X-OalgoPay-Event-Id`: globally unique `evt_…` ID (use this to deduplicate retries)
- `X-OalgoPay-Signature`: `t=<unix_seconds>,v1=<hex_hmac_sha256>`

Compute the expected signature as:

```text
HMAC-SHA256(webhook_secret, "<t>." + raw_request_body)
```

Always compare with a constant-time function and reject timestamps older than ~5 minutes.
