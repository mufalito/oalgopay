#!/usr/bin/env bash
# OalgoPay quickstart — Merchant Invoices, Payment Links, Payouts, and Wallet Sign-In.
#
# Usage:
#   GATEWAY=http://127.0.0.1:8096 \
#   MERCHANT_KEY=merchant_... \
#   PAYOUT_KEY=payouts_... \
#   AUTH_KEY=auth_... \
#   ./quickstart.sh
set -euo pipefail

GATEWAY="${GATEWAY:-http://127.0.0.1:8096}"
MERCHANT_KEY="${MERCHANT_KEY:?set MERCHANT_KEY (Admin -> API Keys -> merchant)}"

echo "=== 1. Create a 2.5 BNT invoice ==="
INV=$(curl -sf -X POST "${GATEWAY}/api/v1/invoices" \
  -H "Authorization: Bearer ${MERCHANT_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"amount_bnt":"2.5","label":"Order #1001","metadata":{"order_id":1001}}')
echo "${INV}"

echo ""
echo "=== 2. Create a reusable payment link (/p/pro-plan) ==="
curl -sf -X POST "${GATEWAY}/api/v1/payment_links" \
  -H "Authorization: Bearer ${MERCHANT_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"slug":"pro-plan","title":"Pro Plan","description":"Monthly subscription","amount_bnt":"5"}' || true
echo ""

if [[ -n "${PAYOUT_KEY:-}" && -n "${RECIPIENT_ADDRESS:-}" ]]; then
  echo "=== 3. Send an idempotent payout ==="
  curl -sf -X POST "${GATEWAY}/api/v1/payouts" \
    -H "Authorization: Bearer ${PAYOUT_KEY}" \
    -H "Content-Type: application/json" \
    -d "{\"address\":\"${RECIPIENT_ADDRESS}\",\"amount_bnt\":\"0.5\",\"memo\":\"withdrawal #77\",\"idempotency_key\":\"withdraw-77\"}"
  echo ""
fi

if [[ -n "${AUTH_KEY:-}" ]]; then
  echo "=== 4. Mint a single-use wallet sign-in challenge ==="
  curl -sf -X POST "${GATEWAY}/api/v1/auth/challenge" \
    -H "Authorization: Bearer ${AUTH_KEY}"
  echo ""
fi
