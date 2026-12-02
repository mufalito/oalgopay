<h1 align="center">OalgoPay</h1>

<p align="center">
  Self-hosted Blocknet (BNT) payment gateway written in Go with a decoupled zero-build frontend.<br>
  Merchant API · hosted pay page · reusable payment links · embeddable widget · signed webhooks · admin panel.<br><br>
  <img src="https://img.shields.io/badge/network-Blocknet%20Mainnet-aaff00?style=flat-square&labelColor=000">
  <img src="https://img.shields.io/badge/go-1.25%2B-aaff00?style=flat-square&labelColor=000">
  <img src="https://img.shields.io/badge/license-MIT-aaff00?style=flat-square&labelColor=000">
</p>

<p align="center">
  <img src="docs/img/pay-page.png" width="280" alt="OalgoPay hosted pay page">
  <img src="docs/img/payment-link.png" width="280" alt="OalgoPay reusable payment link">
  <br><br>
  <img src="docs/img/admin-overview.png" width="440" alt="OalgoPay admin overview">
  <img src="docs/img/admin-invoices.png" width="440" alt="OalgoPay admin invoices">
  <br>
  <img src="docs/img/admin-links.png" width="440" alt="OalgoPay admin payment links">
</p>

---

- **100% drop-in compatible** with existing `config.json`, `data/gateway.db` SQLite databases, and the v1 Merchant / Payouts / Sign-In REST APIs.
- **Pure-Go single binary** (`CGO_ENABLED=0`, `modernc.org/sqlite`, stdlib `net/http`, `crypto/ed25519`, `crypto/pbkdf2`, `log/slog`).
- **Decoupled architecture**: `backend/` (JSON REST API + SSE + background workers) and `frontend/` (vanilla HTML/ES modules/CSS for `/pay/{id}`, `/p/{slug}`, `/admin`, `/setup`, and `widget.js`).

## Features

- **Merchant Invoices API** (`POST/GET /api/v1/invoices`, `POST /api/v1/invoices/{id}/cancel`): exact integer BNT↔atomic arithmetic (≤ 8 dp), `INV-` memo matching, height-guarded exact-amount fallback, `blocknet://` URIs, `bntpay.com` links, and SVG QR codes.
- **Reusable Payment Links** (`/p/{slug}`, `GET/POST/DELETE /api/v1/payment_links`): fixed-price items or open-amount tips/donations that instantiate fresh `INV-...` invoices on checkout.
- **Embeddable Checkout Widget** (`/widget.js`): drop-in modal checkout (`data-oalgopay-invoice`, `data-oalgopay-link`, or `OalgoPay.open()` / `OalgoPay.openLink()`) with `postMessage` status callbacks.
- **Payouts API** (`POST/GET /api/v1/payouts`): isolated `payouts` API key + atomic `idempotency_key` reservation so concurrent retries can never double-spend.
- **Wallet Sign-In Verification API** (`POST /api/v1/auth/challenge`, `POST /api/v1/auth/verify`): isolated `auth` API key for "Sign in with Blocknet wallet" in external services.
- **Signed Webhooks**: `payment.seen`, `invoice.confirmed`, `invoice.expired` signed with `X-OalgoPay-Signature: t=<unix>,v1=<hex>` and 5-step exponential retry (`30s` → `2h`).
- **Live SSE Updates**: instant pay-page updates for `seen`, confirmation ticks (`1/N → 2/N → …`), and `confirmed`, with anti-double-pay UI controls.
- **Security**: PBKDF2-SHA256 hashed admin password at rest (with legacy plaintext `config.json` compatibility), `/admin/login` IP lockout, opt-in `trust_proxy_headers`, loopback-bound setup mode, and zero wallet key custody.

## Quick Start

```bash
# Build static binary & run
make build
./bin/gateway

# Or run directly
make run

# Run full test suite with race detector
make test
```

Open `http://127.0.0.1:8096/setup` on first run (or copy `config.example.json` to `config.json` and edit it).

### Embed Checkout on Any Page

```html
<script src="https://pay.yoursite.com/widget.js"></script>
<button data-oalgopay-invoice="INV-ABCDEFGH">Pay with BNT</button>
<button data-oalgopay-link="donate">Donate BNT</button>
```

## Examples

Zero-dependency integration examples live in [`examples/`](examples/README.md):

- [`examples/curl/quickstart.sh`](examples/curl/quickstart.sh) — Invoices, payment links, payouts, and wallet sign-in via `curl`
- [`examples/html-widget/index.html`](examples/html-widget/index.html) — Drop-in modal checkout with `widget.js` and `onPaid` callbacks
- [`examples/node/shop-and-webhook.mjs`](examples/node/shop-and-webhook.mjs) — Node.js store checkout + HMAC-SHA256 webhook receiver
- [`examples/go/main.go`](examples/go/main.go) — Go stdlib invoice creation + signed webhook receiver
- [`examples/python/shop_and_payouts.py`](examples/python/shop_and_payouts.py) — Python stdlib invoices, idempotent payouts, and signed webhooks

## Architecture

- `backend/cmd/gateway` — binary entrypoint (`--config`, `--host`, `--port`) and graceful shutdown.
- `backend/internal/config` — `config.json` + `OALGOPAY_*` env loader, setup-mode detection, `data/session_secret`.
- `backend/internal/db` — pure-Go SQLite store (WAL, FK, 1:1 legacy schema compatibility, atomic payout idempotency, payment links).
- `backend/internal/blocknet` — Blocknet core daemon REST + SSE client (`api.cookie` auth with 401 re-read & retry).
- `backend/internal/invoices` — exact integer BNT↔atomic conversion, `INV-` ID minting, pure payment matcher, SVG QR generator.
- `backend/internal/watcher` — 2016-block startup reconciliation, SSE consumer, adaptive 5s/60s polling, 30s expiry sweep, opt-in `OALGOPAY_WALLET_PASSWORD_FILE` auto-reload.
- `backend/internal/webhooks` — HMAC-SHA256 signed webhook dispatcher with exponential retry.
- `backend/internal/handle` — `blocknet.id` `$handle` resolution with stdlib Ed25519 signature verification.
- `backend/internal/sse` — in-process pub/sub broker for real-time `/pay/{id}/events` status updates.
- `backend/internal/api` — Merchant, Payment Links, Payouts, Sign-In, Public Pay, Admin JSON, Setup, and OpenAPI (`/docs`, `/openapi.json`) handlers.
- `frontend/` — decoupled static UI (`pay/`, `link/`, `admin/`, `setup/`, `shared/`, `widget.js`).

## License

[MIT](LICENSE)
