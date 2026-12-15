# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Two audiences, served equally:

- Shop and site operators who want to accept Blocknet (BNT) payments on their own server and website, without handing custody of coins or wallet credentials to a third party.
- Developers integrating payments, payouts, payment links, or wallet sign-in into stores and services via the gateway's APIs and stock integration examples.

## Product Purpose

OalgoPay is a self-hosted Blocknet payment gateway: one ready-to-run program that runs beside the operator's own Blocknet wallet/core software and turns it into a payment service — hosted payment pages, reusable payment links, an embeddable checkout widget, payouts, wallet sign-in, signed webhooks, live payment-status updates, and an admin panel. Success on the landing page means the visitor installs it (Docker Compose path) and completes the first-run setup wizard in their browser; for developers, it additionally means reaching the API documentation and integration examples.

## Positioning

Self-custody is the mechanism a hosted processor cannot truthfully copy: the gateway never holds the operator's coins or wallet passwords, all records live in a single SQLite file on the operator's own server, and existing `config.json` / `gateway.db` deployments and the v1 Merchant, Payouts, and Sign-In APIs keep working unchanged (drop-in compatibility).

## Operating Context

Operators run OalgoPay on their own server or VPS next to a Blocknet Core daemon. First setup happens in a browser-bound setup wizard on the operator's own machine; reverse-proxy exposure is an explicit later opt-in. Developers evaluate it through the REST API, signed webhooks, and the zero-dependency examples (curl, HTML widget, Node, Go, Python). Install paths that exist today: Docker Compose from the repository files, or compiling from source per the README. No published release downloads exist yet, so the landing must not claim a hosted binary download.

## Capabilities and Constraints

Confirmed capabilities: exact-amount BNT invoices (integer arithmetic, up to 8 decimal places) with QR codes and payment links; reusable payment links; an embeddable checkout widget; payouts protected against accidental double payment; wallet sign-in verification; signed webhooks with retries; real-time payment-page updates; admin panel with lockout and exports.

Constraints: the landing page is a single self-contained static HTML file served from `docs/` via GitHub Pages (no build step, no external assets). The interactive payment demo and the developer sections (API drawers, package inspector, code examples) are part of the product surface and stay. Install guidance on the landing shows the Docker Compose and setup-wizard path; source-build instructions live in the README for developers. Landing copy leads with outcomes, with developer detail retained in dedicated sections.

## Brand Commitments

Name: OalgoPay. Open source under MIT. The repo's established accent colors are lime `#aaff00` and sky `#38bdf8` (README badges and palette derivation). Binding user direction for the landing redesign: a 2009–2011 visual era. Recorded without expansion here; the visual world itself is decided in the design workflow and recorded in DESIGN.md.

## Evidence on Hand

- `README.md` — feature claims, quick start, architecture, and links to the shipped examples.
- `examples/` — five runnable integration examples (curl, HTML widget, Node, Go, Python).
- `docs/img/` — six real product screenshots (pay page, payment link, admin screens).
- `backend/` — Go gateway with its own test suite; the gateway serves its own OpenAPI docs at `/docs`.
- The landing's interactive payment simulation is a clearly labelled demo, not a live wallet.

Absences to respect: no testimonials, customer logos, pricing, benchmarks, or hosted-release downloads exist. Do not fabricate any of them.

## Product Principles

1. Self-custody by design: the operator's wallet never leaves their server.
2. Appliance simplicity: one program and one records file, nothing extra to operate.
3. Money moves exactly once: amounts are exact and payouts cannot double-pay by accident.
4. Honest install path: show the installation route that actually exists today.
5. Depth on demand: developer detail is fully present without blocking operators from the install path.
