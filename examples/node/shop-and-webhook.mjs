// Zero-dependency Node.js (18+) store backend + HMAC-SHA256 webhook receiver.
//
// Run:
//   OALGOPAY_URL=http://127.0.0.1:8096 \
//   OALGOPAY_MERCHANT_KEY=merchant_... \
//   OALGOPAY_WEBHOOK_SECRET=... \
//   node shop-and-webhook.mjs

import http from "node:http";
import crypto from "node:crypto";

const GATEWAY = (process.env.OALGOPAY_URL || "http://127.0.0.1:8096").replace(/\/+$/, "");
const MERCHANT_KEY = process.env.OALGOPAY_MERCHANT_KEY || "";
const WEBHOOK_SECRET = process.env.OALGOPAY_WEBHOOK_SECRET || "";
const PORT = Number(process.env.PORT || 4000);

const processedEvents = new Set(); // Use a DB table in production!

function verifySignature(secret, header, rawBody, maxAgeSec = 300) {
  if (!header) return false;
  const parts = Object.fromEntries(header.split(",").map((kv) => kv.split("=", 2)));
  const ts = Number(parts.t);
  const v1 = parts.v1 || "";
  if (!Number.isFinite(ts) || !v1) return false;
  if (Math.abs(Math.floor(Date.now() / 1000) - ts) > maxAgeSec) return false;

  const expected = crypto
    .createHmac("sha256", secret)
    .update(`${ts}.`)
    .update(rawBody)
    .digest("hex");

  const a = Buffer.from(v1, "utf8");
  const b = Buffer.from(expected, "utf8");
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}

async function createInvoice({ amountBnt, label, metadata }) {
  const resp = await fetch(`${GATEWAY}/api/v1/invoices`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${MERCHANT_KEY}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ amount_bnt: amountBnt, label, metadata }),
  });
  if (!resp.ok) {
    throw new Error(`OalgoPay ${resp.status}: ${await resp.text()}`);
  }
  return resp.json();
}

const server = http.createServer(async (req, res) => {
  // 1. Store checkout endpoint: POST /checkout -> returns { invoice_id, pay_url }
  if (req.method === "POST" && req.url === "/checkout") {
    try {
      const orderId = `ord_${crypto.randomBytes(4).toString("hex")}`;
      const inv = await createInvoice({
        amountBnt: "2.5",
        label: `Digital Product (${orderId})`,
        metadata: { order_id: orderId },
      });
      res.writeHead(201, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ order_id: orderId, invoice_id: inv.id, pay_url: inv.pay_url }));
    } catch (err) {
      res.writeHead(502, { "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: err.message }));
    }
    return;
  }

  // 2. Signed webhook receiver: POST /webhooks/oalgopay
  if (req.method === "POST" && req.url === "/webhooks/oalgopay") {
    const chunks = [];
    for await (const c of req) chunks.push(c);
    const rawBody = Buffer.concat(chunks);

    if (!verifySignature(WEBHOOK_SECRET, req.headers["x-oalgopay-signature"], rawBody)) {
      res.writeHead(401).end("invalid signature");
      return;
    }

    const payload = JSON.parse(rawBody.toString("utf8"));
    if (processedEvents.has(payload.event_id)) {
      res.writeHead(200).end("duplicate ignored");
      return;
    }
    processedEvents.add(payload.event_id);

    console.log(`[webhook] ${payload.event} (${payload.event_id})`, {
      invoice_id: payload.invoice?.id,
      status: payload.invoice?.status,
      order_id: payload.invoice?.metadata?.order_id,
    });

    if (payload.event === "payment.seen") {
      // Mark order as "payment detected, awaiting confirmations"
    } else if (payload.event === "invoice.confirmed") {
      // Fulfill order / grant access / credit user account
      console.log(`  -> Fulfilling order ${payload.invoice?.metadata?.order_id}!`);
    } else if (payload.event === "invoice.expired") {
      // Release reserved inventory
    }

    res.writeHead(200).end("ok");
    return;
  }

  res.writeHead(404).end("not found");
});

server.listen(PORT, () => {
  console.log(`Demo store listening on http://127.0.0.1:${PORT}`);
  console.log(`  POST /checkout          -> creates a 2.5 BNT OalgoPay invoice`);
  console.log(`  POST /webhooks/oalgopay -> verifies X-OalgoPay-Signature`);
});
