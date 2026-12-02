import { API_BASE, apiFetch, copyText, escapeHTML, shortStr } from "/shared/api.js";

const parts = window.location.pathname.split("/").filter(Boolean);
const invID = parts[parts.length - 1];
const isEmbed = new URLSearchParams(window.location.search).get("embed") === "1";

if (isEmbed) {
  const wrap = document.querySelector(".pay-container");
  if (wrap) wrap.style.margin = "12px auto";
}

let invoice = null;
let countdownTimer = null;
let pollTimer = null;
let sseSource = null;
let lastNotifiedKey = "";

function setBadge(status) {
  const el = document.getElementById("status-badge");
  el.textContent = status;
  el.className = `badge badge-${status}`;
}

function updateCountdown() {
  const el = document.getElementById("countdown");
  if (!invoice) return;
  if (invoice.status === "confirmed") {
    el.textContent = "Paid";
    return;
  }
  if (invoice.status === "expired" || invoice.status === "cancelled") {
    el.textContent = invoice.status;
    return;
  }
  const left = Math.max(0, invoice.expires_at - Math.floor(Date.now() / 1000));
  const m = Math.floor(left / 60);
  const s = left % 60;
  el.textContent = `${m}m ${String(s).padStart(2, "0")}s`;
}

function renderStatus(sv) {
  if (!sv) return;
  if (invoice) invoice.status = sv.status;
  setBadge(sv.status);
  updateCountdown();

  const statusCard = document.getElementById("status-card");
  statusCard.classList.remove("hidden");

  const confEl = document.getElementById("conf-progress");
  if (sv.status === "confirmed") {
    confEl.textContent = `Confirmed (${sv.confirmations}/${sv.confirmations_required})`;
  } else if (sv.status === "seen") {
    confEl.textContent = `Confirming ${sv.confirmations}/${sv.confirmations_required}`;
  } else if (sv.status === "pending") {
    confEl.textContent = "Waiting for payment…";
  } else {
    confEl.textContent = sv.status;
  }

  const notes = [];
  if (sv.status === "confirmed") {
    notes.push(`<div class="banner banner-ok">Payment confirmed (${escapeHTML(sv.paid_bnt)} BNT). You may close this page.</div>`);
  } else if (sv.status === "seen" && !sv.underpaid) {
    notes.push(`<div class="banner banner-ok">Payment detected (${escapeHTML(sv.paid_bnt)} BNT) — waiting for confirmations (${sv.confirmations}/${sv.confirmations_required}). Please do not send again.</div>`);
  } else if (sv.underpaid) {
    notes.push(`<div class="banner banner-warn">Partial payment received (${escapeHTML(sv.paid_bnt)} BNT). Please send the remaining balance with the same memo.</div>`);
  }
  if (sv.overpaid) {
    notes.push(`<div class="banner banner-warn">Overpayment detected (${escapeHTML(sv.paid_bnt)} BNT received).</div>`);
  }
  if (sv.late_payment) {
    notes.push(`<div class="banner banner-warn">Late payment received after invoice expiry.</div>`);
  }
  document.getElementById("status-notes").innerHTML = notes.join("");

  // Prevent accidental double-payment once full payment is seen or invoice is terminal.
  const hidePayControls = (sv.status === "seen" && !sv.underpaid) || sv.status === "confirmed" || sv.status === "cancelled";
  document.getElementById("qr-section").classList.toggle("hidden", hidePayControls);
  document.getElementById("action-buttons").classList.toggle("hidden", hidePayControls);

  const listEl = document.getElementById("payments-list");
  if (sv.payments && sv.payments.length > 0) {
    listEl.innerHTML = sv.payments
      .map(
        (p) => `
      <div class="copy-row" style="margin-top: 8px;">
        <div>
          <div class="mono">${escapeHTML(p.amount_bnt)} BNT</div>
          <a class="mono small" href="${escapeHTML(p.tx_url)}" target="_blank" rel="noopener">${escapeHTML(shortStr(p.txid, 12, 10))}</a>
        </div>
        <span class="badge badge-${p.confirmations >= sv.confirmations_required ? "confirmed" : "seen"}">${p.confirmations} conf</span>
      </div>`,
      )
      .join("");
  } else {
    listEl.innerHTML = sv.status === "pending"
      ? `<div class="muted small">No transactions matched yet. Already sent? Payments appear as soon as your transaction is included in a block — please do not send twice.</div>`
      : `<div class="muted small">No transactions matched yet.</div>`;
  }

  if (isEmbed && window.parent && window.parent !== window) {
    const key = `${sv.status}:${sv.confirmations}:${sv.paid_atomic}`;
    if (key !== lastNotifiedKey) {
      lastNotifiedKey = key;
      window.parent.postMessage(
        {
          type: "oalgopay:status",
          invoice_id: sv.id,
          status: sv.status,
          confirmations: sv.confirmations,
          confirmations_required: sv.confirmations_required,
          paid_bnt: sv.paid_bnt,
        },
        "*",
      );
    }
  }

  if (sv.status === "confirmed" || sv.status === "cancelled") {
    stopUpdates();
  }
}

function stopUpdates() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
  if (sseSource) {
    sseSource.close();
    sseSource = null;
  }
}

function startLiveUpdates() {
  if (invoice.status === "confirmed" || invoice.status === "cancelled") return;

  // Prefer SSE for instant updates, with a gentle 10s polling fallback.
  try {
    sseSource = new EventSource(`${API_BASE}/pay/${encodeURIComponent(invID)}/events`);
    sseSource.addEventListener("status", (ev) => {
      try {
        renderStatus(JSON.parse(ev.data));
      } catch { /* ignore */ }
    });
  } catch { /* fallback to polling */ }

  pollTimer = setInterval(async () => {
    try {
      const sv = await apiFetch(`/pay/${encodeURIComponent(invID)}/status`);
      renderStatus(sv);
    } catch { /* ignore transient poll errors */ }
  }, 10000);
}

async function init() {
  try {
    invoice = await apiFetch(`/pay/${encodeURIComponent(invID)}/info`);
  } catch (err) {
    const errBox = document.getElementById("error-box");
    errBox.textContent = err.message || "Invoice not found";
    errBox.classList.remove("hidden");
    setBadge("err");
    return;
  }

  document.getElementById("pay-card").classList.remove("hidden");
  document.getElementById("inv-label").textContent = invoice.label || invoice.id;
  document.getElementById("inv-amount").textContent = invoice.amount_bnt;
  document.getElementById("inv-display").textContent = invoice.display || invoice.address;
  document.getElementById("inv-amount-copy").textContent = invoice.amount_bnt;
  document.getElementById("inv-memo").textContent = invoice.memo;
  document.getElementById("qr-img").src = `${API_BASE}${invoice.qr_url}`;
  document.getElementById("open-wallet").href = invoice.uri;
  document.getElementById("bntpay-link").href = invoice.bntpay_url;

  document.getElementById("copy-addr").onclick = (e) => copyText(invoice.address || invoice.display, e.target);
  document.getElementById("copy-amt").onclick = (e) => copyText(invoice.amount_bnt, e.target);
  document.getElementById("copy-memo").onclick = (e) => copyText(invoice.memo, e.target);

  renderStatus(invoice);
  countdownTimer = setInterval(updateCountdown, 1000);
  startLiveUpdates();
}

init();
