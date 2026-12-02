#!/usr/bin/env python3
"""Zero-dependency Python stdlib example for OalgoPay:
  - Create a merchant invoice
  - Send an idempotent payout
  - Run a signed webhook receiver (verifies X-OalgoPay-Signature)

Run:
  OALGOPAY_URL=http://127.0.0.1:8096 \
  OALGOPAY_MERCHANT_KEY=merchant_... \
  OALGOPAY_WEBHOOK_SECRET=... \
  python3 shop_and_payouts.py
"""
from __future__ import annotations

import hashlib
import hmac
import json
import os
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, HTTPServer

GATEWAY = os.environ.get("OALGOPAY_URL", "http://127.0.0.1:8096").rstrip("/")
MERCHANT_KEY = os.environ.get("OALGOPAY_MERCHANT_KEY", "")
PAYOUT_KEY = os.environ.get("OALGOPAY_PAYOUT_KEY", "")
WEBHOOK_SECRET = os.environ.get("OALGOPAY_WEBHOOK_SECRET", "")

SEEN_EVENTS: set[str] = set()  # Persist in your DB in production


def api_post(path: str, token: str, payload: dict) -> dict:
    req = urllib.request.Request(
        f"{GATEWAY}{path}",
        data=json.dumps(payload).encode(),
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=15) as resp:
        return json.loads(resp.read())


def create_invoice(amount_bnt: str, label: str, metadata: dict | None = None) -> dict:
    return api_post(
        "/api/v1/invoices",
        MERCHANT_KEY,
        {"amount_bnt": amount_bnt, "label": label, "metadata": metadata or {}},
    )


def send_payout(address: str, amount_bnt: str, idempotency_key: str, memo: str = "") -> dict:
    """Retry-safe payout: re-sending with the same idempotency_key never double-pays."""
    return api_post(
        "/api/v1/payouts",
        PAYOUT_KEY,
        {
            "address": address,
            "amount_bnt": amount_bnt,
            "memo": memo,
            "idempotency_key": idempotency_key,
        },
    )


def verify_signature(secret: str, header: str, raw_body: bytes, max_age: int = 300) -> bool:
    parts = dict(p.split("=", 1) for p in header.split(",") if "=" in p)
    ts = parts.get("t", "")
    v1 = parts.get("v1", "")
    if not ts.isdigit() or not v1:
        return False
    if abs(int(time.time()) - int(ts)) > max_age:
        return False
    expected = hmac.new(secret.encode(), f"{ts}.".encode() + raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(v1, expected)


class WebhookHandler(BaseHTTPRequestHandler):
    def do_POST(self):
        if self.path != "/webhooks/oalgopay":
            self.send_response(404)
            self.end_headers()
            return
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length)
        sig = self.headers.get("X-OalgoPay-Signature", "")
        if not verify_signature(WEBHOOK_SECRET, sig, raw):
            self.send_response(401)
            self.end_headers()
            self.wfile.write(b"invalid signature")
            return

        payload = json.loads(raw)
        event_id = payload.get("event_id", "")
        if event_id not in SEEN_EVENTS:
            SEEN_EVENTS.add(event_id)
            inv = payload.get("invoice") or {}
            print(f"[webhook] {payload.get('event')} ({event_id}) invoice={inv.get('id')} status={inv.get('status')}")
            if payload.get("event") == "invoice.confirmed":
                print(f"  -> Fulfilling order metadata={inv.get('metadata')}")

        self.send_response(200)
        self.end_headers()
        self.wfile.write(b"ok")


if __name__ == "__main__":
    if MERCHANT_KEY:
        inv = create_invoice("1.0", "Python Demo Order #1", {"order_id": 1})
        print(f"Created invoice {inv['id']} -> {inv['pay_url']}")
    print("Webhook receiver listening on http://127.0.0.1:4002/webhooks/oalgopay")
    HTTPServer(("127.0.0.1", 4002), WebhookHandler).serve_forever()
