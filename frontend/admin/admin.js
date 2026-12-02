import { apiFetch, copyText, escapeHTML, explorerTxURL, formatBNT, formatTime, shortStr } from "/shared/api.js";

let currentTab = "overview";
let invoiceStatusFilter = "";
let metricsDays = 14;

const contentEl = document.getElementById("tab-content");
const flashEl = document.getElementById("flash");

function showFlash(kind, html) {
  flashEl.innerHTML = html ? `<div class="banner banner-${kind}">${html}</div>` : "";
}

async function checkAuth() {
  const me = await apiFetch("/admin/api/me");
  if (me.setup_mode) {
    window.location.href = "/setup";
    return;
  }
  document.getElementById("version-tag").textContent = me.version ? `v${me.version}` : "";
  if (me.authenticated) {
    document.getElementById("login-view").classList.add("hidden");
    document.getElementById("app-view").classList.remove("hidden");
    document.getElementById("logout-btn").classList.remove("hidden");
    loadTab(currentTab);
  } else {
    document.getElementById("login-view").classList.remove("hidden");
    document.getElementById("app-view").classList.add("hidden");
    document.getElementById("logout-btn").classList.add("hidden");
  }
}

document.getElementById("login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const errEl = document.getElementById("login-error");
  errEl.classList.add("hidden");
  const pw = document.getElementById("admin-pw").value;
  try {
    await apiFetch("/admin/login", { method: "POST", body: { password: pw } });
    document.getElementById("admin-pw").value = "";
    await checkAuth();
  } catch (err) {
    errEl.textContent = err.message;
    errEl.classList.remove("hidden");
  }
});

document.getElementById("logout-btn").addEventListener("click", async () => {
  await apiFetch("/admin/logout", { method: "POST" });
  await checkAuth();
});

document.getElementById("nav-tabs").addEventListener("click", (e) => {
  const btn = e.target.closest(".tab-btn");
  if (!btn) return;
  document.querySelectorAll(".tab-btn").forEach((b) => b.classList.remove("active"));
  btn.classList.add("active");
  showFlash("", "");
  loadTab(btn.dataset.tab);
});

async function loadTab(tab) {
  currentTab = tab;
  contentEl.innerHTML = `<div class="muted small">Loading…</div>`;
  try {
    if (tab === "overview") await renderOverview();
    else if (tab === "invoices") await renderInvoices();
    else if (tab === "links") await renderLinks();
    else if (tab === "webhooks") await renderWebhooks();
    else if (tab === "send") await renderSend();
    else if (tab === "keys") await renderKeys();
    else if (tab === "settings") await renderSettings();
  } catch (err) {
    if (err.status === 401) {
      await checkAuth();
      return;
    }
    contentEl.innerHTML = `<div class="banner banner-err">${escapeHTML(err.message)}</div>`;
  }
}

// --- Overview ---------------------------------------------------------------

function renderVolumeChartSVG(series) {
  if (!series || series.length === 0) return "";
  const W = 760, H = 180, padL = 44, padR = 12, padT = 14, padB = 26;
  const plotW = W - padL - padR;
  const plotH = H - padT - padB;
  const maxAtoms = Math.max(1, ...series.map((d) => d.volume_atomic || 0));
  const step = plotW / series.length;
  const barW = Math.max(4, Math.min(28, step * 0.62));

  const gridLines = [0, 0.5, 1].map((frac) => {
    const y = padT + plotH * (1 - frac);
    const label = formatBNT(Math.round(maxAtoms * frac));
    return `
      <line x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" stroke="#262b38" stroke-dasharray="3,3" />
      <text x="${padL - 6}" y="${(y + 4).toFixed(1)}" text-anchor="end" fill="#8b94a7" font-size="10" font-family="monospace">${escapeHTML(label)}</text>`;
  }).join("");

  const labelEvery = Math.max(1, Math.ceil(series.length / 7));
  const bars = series.map((d, i) => {
    const cx = padL + step * i + step / 2;
    const x = cx - barW / 2;
    const h = d.volume_atomic > 0 ? Math.max(3, (d.volume_atomic / maxAtoms) * plotH) : 0;
    const y = padT + plotH - h;
    const dateLabel = i % labelEvery === 0 || i === series.length - 1
      ? `<text x="${cx.toFixed(1)}" y="${H - 6}" text-anchor="middle" fill="#8b94a7" font-size="10" font-family="monospace">${escapeHTML(d.date.slice(5))}</text>`
      : "";
    const tip = `${d.date}: ${d.volume_bnt} BNT (${d.confirmed_count} confirmed, ${d.created_count} created, ${d.payouts_bnt} BNT sent)`;
    return `
      <g>
        <title>${escapeHTML(tip)}</title>
        <rect x="${x.toFixed(1)}" y="${padT}" width="${barW.toFixed(1)}" height="${plotH}" fill="transparent" />
        ${h > 0 ? `<rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${barW.toFixed(1)}" height="${h.toFixed(1)}" rx="3" fill="#aaff00" />` : `<rect x="${x.toFixed(1)}" y="${(padT + plotH - 2).toFixed(1)}" width="${barW.toFixed(1)}" height="2" rx="1" fill="#262b38" />`}
        ${dateLabel}
      </g>`;
  }).join("");

  return `<svg viewBox="0 0 ${W} ${H}" style="width:100%;height:auto;display:block;">${gridLines}${bars}</svg>`;
}

async function renderOverview() {
  const [data, metrics] = await Promise.all([
    apiFetch("/admin/api/overview"),
    apiFetch(`/admin/api/metrics?days=${metricsDays}`),
  ]);
  const node = data.node || {};
  const wallet = data.wallet || {};
  const counts = data.counts || {};
  const bal = wallet.balance || {};

  const balRows = ["total", "spendable", "pending", "pending_unconfirmed"]
    .filter((k) => typeof bal[k] === "number")
    .map((k) => `<div class="stat"><div class="k">${escapeHTML(k)}</div><div class="v mono">${formatBNT(bal[k])}</div></div>`)
    .join("");

  let syncBanner = "";
  if (typeof bal.synced_height === "number" && typeof bal.chain_height === "number" && bal.chain_height > 0 && bal.synced_height < bal.chain_height) {
    const pct = Math.min(100, Math.floor((bal.synced_height / bal.chain_height) * 100));
    syncBanner = `<div class="banner banner-warn">Wallet syncing: <span class="mono">${bal.synced_height} / ${bal.chain_height}</span> (${pct}%)</div>`;
  }

  const handleHTML = data.handle_info
    ? `<div class="card">
        <div class="row">
          <strong>Handle (${escapeHTML(data.handle_info.handle)})</strong>
          <span class="badge badge-${data.handle_info.verified ? "ok" : "err"}">${data.handle_info.verified ? "Ed25519 Verified" : "Unverified"}</span>
        </div>
        <div class="small muted mono break-all" style="margin-top:8px;">
          ${escapeHTML(data.handle_info.address || data.handle_info.error || "")}
        </div>
      </div>`
    : "";

  contentEl.innerHTML = `
    <div class="grid-2">
      <div class="card">
        <div class="row">
          <strong>Blocknet Core</strong>
          <span class="badge badge-${node.ok ? "ok" : "err"}">${node.ok ? "Connected" : "Offline"}</span>
        </div>
        <div class="small muted" style="margin-top: 10px;">
          ${node.ok
            ? `Height: <span class="mono">${node.height ?? 0}</span> · Peers: <span class="mono">${node.peers ?? 0}</span> · Mempool: <span class="mono">${node.mempool_size ?? 0}</span>${node.syncing ? " · Syncing" : ""}`
            : escapeHTML(node.error || "unreachable")}
        </div>
      </div>
      <div class="card">
        <div class="row">
          <strong>Wallet</strong>
          <span class="badge badge-${wallet.locked || wallet.not_loaded || wallet.error ? "err" : "ok"}">
            ${wallet.not_loaded ? "Not Loaded" : wallet.locked ? "Locked" : wallet.error ? "Error" : "Ready"}
          </span>
        </div>
        <div class="small mono muted break-all" style="margin-top: 10px;">
          ${escapeHTML(wallet.address || wallet.error || "No address")}
        </div>
      </div>
    </div>

    ${syncBanner}
    ${balRows ? `<div class="card"><strong style="display:block;margin-bottom:10px;">Wallet Balance (BNT)</strong><div class="grid-stats">${balRows}</div></div>` : ""}

    ${handleHTML}

    <div class="card">
      <div class="row" style="margin-bottom: 12px;">
        <strong>Gateway Analytics (Daily Confirmed BNT)</strong>
        <div style="display:flex; gap:6px;">
          ${[7, 14, 30].map((d) => `<button class="btn btn-sm ${metricsDays === d ? "" : "btn-secondary"}" data-days="${d}">${d}d</button>`).join("")}
        </div>
      </div>
      <div class="grid-stats" style="margin-bottom: 14px;">
        <div class="stat"><div class="k">Total Volume</div><div class="v mono">${escapeHTML(metrics.total_volume_bnt)} <span class="small muted">BNT</span></div></div>
        <div class="stat"><div class="k">24h Volume</div><div class="v mono">${escapeHTML(metrics.volume_24h_bnt)} <span class="small muted">BNT</span></div></div>
        <div class="stat"><div class="k">Conversion</div><div class="v mono">${Number(metrics.conversion_rate || 0).toFixed(0)}%</div></div>
        <div class="stat"><div class="k">Payouts Sent</div><div class="v mono">${escapeHTML(metrics.total_payouts_bnt)} <span class="small muted">BNT</span></div></div>
        <div class="stat"><div class="k">Webhooks OK</div><div class="v mono">${Number(metrics.webhook_success_rate || 0).toFixed(0)}%</div></div>
      </div>
      ${renderVolumeChartSVG(metrics.series)}
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Invoices</strong>
      <div class="grid-stats">
        ${["pending", "seen", "confirmed", "expired", "cancelled"]
          .map((st) => `<div class="stat"><div class="k">${st}</div><div class="v">${counts[st] ?? 0}</div></div>`)
          .join("")}
      </div>
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Load Wallet on Core (one-shot, password never stored)</strong>
      <form id="wallet-load-form" class="grid-2">
        <div class="field"><label>Wallet file path</label><input name="wallet_path" placeholder="/wallets/shop.wallet" required /></div>
        <div class="field"><label>Wallet password</label><input name="wallet_password" type="password" required /></div>
        <div style="grid-column: 1 / -1;"><button class="btn btn-secondary" type="submit">Load Wallet</button></div>
      </form>
    </div>
  `;

  contentEl.querySelectorAll("[data-days]").forEach((b) => {
    b.onclick = () => {
      metricsDays = Number(b.dataset.days);
      renderOverview();
    };
  });

  document.getElementById("wallet-load-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      const res = await apiFetch("/admin/api/wallet/load", {
        method: "POST",
        body: { wallet_path: fd.get("wallet_path"), wallet_password: fd.get("wallet_password") },
      });
      showFlash("ok", `Wallet ${escapeHTML(res.status)} — payments are being watched again.`);
      renderOverview();
    } catch (err) {
      showFlash("err", `Wallet not loaded: ${escapeHTML(err.message)}`);
    }
  });
}

// --- Invoices ---------------------------------------------------------------

async function renderInvoices() {
  const qs = invoiceStatusFilter ? `?status=${encodeURIComponent(invoiceStatusFilter)}&limit=50` : "?limit=50";
  const data = await apiFetch(`/admin/api/invoices${qs}`);
  const rows = data.invoices || [];

  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Create Invoice</strong>
      <form id="create-inv-form" class="grid-2">
        <div class="field"><label>Amount (BNT)</label><input name="amount_bnt" placeholder="12.5" required /></div>
        <div class="field"><label>Label (optional)</label><input name="label" placeholder="Order #1001" /></div>
        <div style="grid-column: 1 / -1;"><button class="btn" type="submit">Create Invoice</button></div>
      </form>
    </div>

    <div class="card">
      <div class="row" style="margin-bottom: 12px; flex-wrap: wrap;">
        <strong>Invoices</strong>
        <div style="display:flex; gap:6px; flex-wrap:wrap; align-items:center;">
          ${["", "pending", "seen", "confirmed", "expired", "cancelled"]
            .map((st) => `<button class="btn btn-sm ${invoiceStatusFilter === st ? "" : "btn-secondary"}" data-filter="${st}">${st || "All"}</button>`)
            .join("")}
          <a class="btn btn-secondary btn-sm" href="/admin/api/invoices/export.csv${invoiceStatusFilter ? `?status=${encodeURIComponent(invoiceStatusFilter)}` : ""}">Export CSV</a>
        </div>
      </div>
      <table>
        <thead><tr><th>ID</th><th>Amount</th><th>Status</th><th>Label</th><th>Created</th><th>Actions</th></tr></thead>
        <tbody>
          ${rows.length === 0 ? `<tr><td colspan="6" class="muted">No invoices</td></tr>` : rows.map((inv) => `
            <tr>
              <td class="mono"><a href="${escapeHTML(inv.pay_url)}" target="_blank">${escapeHTML(inv.id)}</a></td>
              <td class="mono">${escapeHTML(inv.amount_bnt)} BNT</td>
              <td><span class="badge badge-${escapeHTML(inv.status)}">${escapeHTML(inv.status)}</span></td>
              <td>${escapeHTML(inv.label || "—")}</td>
              <td class="small muted">${escapeHTML(formatTime(inv.created_at))}</td>
              <td>
                <button class="btn btn-secondary btn-sm" data-view="${escapeHTML(inv.id)}">Details</button>
                <button class="btn btn-secondary btn-sm" data-copy-url="${escapeHTML(inv.pay_url)}">Copy Link</button>
              </td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>
    <div id="inv-detail"></div>
  `;

  document.getElementById("create-inv-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = { amount_bnt: fd.get("amount_bnt") };
    if (fd.get("label")) body.label = fd.get("label");
    try {
      const created = await apiFetch("/admin/api/invoices", { method: "POST", body });
      showFlash("ok", `Created <span class="mono">${escapeHTML(created.id)}</span> — <a href="${escapeHTML(created.pay_url)}" target="_blank">${escapeHTML(created.pay_url)}</a>`);
      renderInvoices();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });

  contentEl.querySelectorAll("[data-filter]").forEach((btn) => {
    btn.onclick = () => {
      invoiceStatusFilter = btn.dataset.filter;
      renderInvoices();
    };
  });
  contentEl.querySelectorAll("[data-copy-url]").forEach((btn) => {
    btn.onclick = () => copyText(btn.dataset.copyUrl, btn);
  });
  contentEl.querySelectorAll("[data-view]").forEach((btn) => {
    btn.onclick = () => renderInvoiceDetail(btn.dataset.view);
  });
}

async function renderInvoiceDetail(invID) {
  const detailEl = document.getElementById("inv-detail");
  const data = await apiFetch(`/admin/api/invoices/${encodeURIComponent(invID)}`);
  const inv = data.invoice;
  const dels = data.deliveries || [];

  detailEl.innerHTML = `
    <div class="card">
      <div class="row" style="margin-bottom: 12px;">
        <strong>Invoice ${escapeHTML(inv.id)}</strong>
        <div style="display:flex; gap:8px;">
          ${inv.status !== "confirmed" && inv.status !== "cancelled" ? `<button id="btn-confirm-inv" class="btn btn-sm">Manual Confirm</button>` : ""}
          ${inv.status === "pending" || inv.status === "seen" ? `<button id="btn-cancel-inv" class="btn btn-danger btn-sm">Cancel</button>` : ""}
          <button id="btn-resend-wh" class="btn btn-secondary btn-sm">Resend Webhooks</button>
        </div>
      </div>
      <div class="small muted">
        Status: <span class="badge badge-${escapeHTML(inv.status)}">${escapeHTML(inv.status)}</span> ·
        Paid: <span class="mono">${escapeHTML(inv.paid_bnt)} / ${escapeHTML(inv.amount_bnt)} BNT</span> ·
        Expires: ${escapeHTML(formatTime(inv.expires_at))}
      </div>
      <div class="small" style="margin-top: 10px;">
        <strong>Payments (${inv.payments.length})</strong>
        ${inv.payments.map((p) => `<div class="mono small"><a href="${escapeHTML(p.tx_url)}" target="_blank">${escapeHTML(p.txid)}</a> (${escapeHTML(p.amount_bnt)} BNT, ${p.confirmations} conf, ${escapeHTML(p.match_method)})</div>`).join("") || `<div class="muted">None</div>`}
      </div>
      <div class="small" style="margin-top: 10px;">
        <strong>Webhook Deliveries (${dels.length})</strong>
        ${dels.map((d) => `<div class="mono small">${escapeHTML(d.event)} · attempts=${d.attempts} · status=${d.last_status ?? "—"} ${d.last_error ? `(${escapeHTML(d.last_error)})` : ""}</div>`).join("") || `<div class="muted">None</div>`}
      </div>
    </div>
  `;

  const confirmBtn = document.getElementById("btn-confirm-inv");
  if (confirmBtn) {
    confirmBtn.onclick = async () => {
      await apiFetch(`/admin/api/invoices/${encodeURIComponent(invID)}/confirm`, { method: "POST" });
      showFlash("ok", `Manually confirmed ${escapeHTML(invID)}.`);
      renderInvoices();
    };
  }
  const cancelBtn = document.getElementById("btn-cancel-inv");
  if (cancelBtn) {
    cancelBtn.onclick = async () => {
      await apiFetch(`/admin/api/invoices/${encodeURIComponent(invID)}/cancel`, { method: "POST" });
      showFlash("ok", `Cancelled ${escapeHTML(invID)}.`);
      renderInvoices();
    };
  }
  document.getElementById("btn-resend-wh").onclick = async () => {
    await apiFetch(`/admin/api/invoices/${encodeURIComponent(invID)}/resend`, { method: "POST" });
    showFlash("ok", `Enqueued invoice.updated webhook for ${escapeHTML(invID)}.`);
    renderInvoiceDetail(invID);
  };
}

// --- Payment Links ----------------------------------------------------------

async function renderLinks() {
  const links = await apiFetch("/admin/api/payment_links");
  const origin = window.location.origin;

  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Create Reusable Payment Link</strong>
      <form id="create-link-form" class="grid-2">
        <div class="field"><label>Title</label><input name="title" placeholder="VIP Pass / Coffee Tip" required /></div>
        <div class="field"><label>Slug (optional, e.g. donate)</label><input name="slug" class="mono" placeholder="auto-generated if blank" /></div>
        <div class="field"><label>Amount BNT (leave blank for open amount)</label><input name="amount_bnt" placeholder="5.0" /></div>
        <div class="field"><label>Description (optional)</label><input name="description" placeholder="Instant BNT checkout" /></div>
        <div style="grid-column: 1 / -1;"><button class="btn" type="submit">Create Link</button></div>
      </form>
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Payment Links</strong>
      <table>
        <thead><tr><th>Slug</th><th>Title</th><th>Amount</th><th>Status</th><th>Actions</th></tr></thead>
        <tbody>
          ${links.length === 0 ? `<tr><td colspan="5" class="muted">No payment links yet</td></tr>` : links.map((l) => `
            <tr>
              <td class="mono"><a href="${escapeHTML(l.url)}" target="_blank">/p/${escapeHTML(l.slug)}</a></td>
              <td>${escapeHTML(l.title)}</td>
              <td class="mono">${l.open_amount ? `<span class="muted">Open</span>` : `${escapeHTML(l.amount_bnt)} BNT`}</td>
              <td><span class="badge badge-${l.active ? "ok" : "err"}">${l.active ? "Active" : "Paused"}</span></td>
              <td style="white-space:nowrap;">
                <button class="btn btn-secondary btn-sm" data-copy-link="${escapeHTML(l.url)}">Copy URL</button>
                <button class="btn btn-secondary btn-sm" data-copy-embed="${escapeHTML(`<script src="${origin}/widget.js"></script>\n<button data-oalgopay-link="${l.slug}">Pay with BNT</button>`)}">Embed</button>
                <button class="btn btn-secondary btn-sm" data-toggle-link="${l.id}">${l.active ? "Pause" : "Enable"}</button>
                <button class="btn btn-danger btn-sm" data-del-link="${l.id}">Delete</button>
              </td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>
  `;

  document.getElementById("create-link-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = { title: fd.get("title") };
    if (fd.get("slug")) body.slug = fd.get("slug");
    if (fd.get("amount_bnt")) body.amount_bnt = fd.get("amount_bnt");
    if (fd.get("description")) body.description = fd.get("description");
    try {
      const created = await apiFetch("/admin/api/payment_links", { method: "POST", body });
      showFlash("ok", `Created link <a class="mono" href="${escapeHTML(created.url)}" target="_blank">${escapeHTML(created.url)}</a>`);
      renderLinks();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });

  contentEl.querySelectorAll("[data-copy-link]").forEach((b) => {
    b.onclick = () => copyText(b.dataset.copyLink, b);
  });
  contentEl.querySelectorAll("[data-copy-embed]").forEach((b) => {
    b.onclick = () => copyText(b.dataset.copyEmbed, b);
  });
  contentEl.querySelectorAll("[data-toggle-link]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/payment_links/${b.dataset.toggleLink}/toggle`, { method: "POST" });
      renderLinks();
    };
  });
  contentEl.querySelectorAll("[data-del-link]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/payment_links/${b.dataset.delLink}`, { method: "DELETE" });
      renderLinks();
    };
  });
}

// --- Webhooks ---------------------------------------------------------------

async function renderWebhooks() {
  const [eps, dels] = await Promise.all([
    apiFetch("/admin/api/webhooks"),
    apiFetch("/admin/api/deliveries?limit=30"),
  ]);

  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Add Webhook Endpoint</strong>
      <form id="add-wh-form" class="row">
        <input name="url" placeholder="https://your-shop.example/webhooks/oalgopay" style="flex:1; background:var(--surface-2); color:var(--text); border:1px solid var(--border); border-radius:8px; padding:9px 12px;" required />
        <button class="btn" type="submit">Add Endpoint</button>
      </form>
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Endpoints</strong>
      <table>
        <thead><tr><th>ID</th><th>URL</th><th>Secret</th><th>Status</th><th>Actions</th></tr></thead>
        <tbody>
          ${eps.length === 0 ? `<tr><td colspan="5" class="muted">No endpoints</td></tr>` : eps.map((ep) => `
            <tr>
              <td class="mono">${ep.id}</td>
              <td class="mono small break-all">${escapeHTML(ep.url)}</td>
              <td class="mono small">${escapeHTML(ep.secret_hint)}</td>
              <td><span class="badge badge-${ep.active ? "ok" : "err"}">${ep.active ? "Active" : "Paused"}</span></td>
              <td style="white-space:nowrap;">
                <button class="btn btn-secondary btn-sm" data-toggle="${ep.id}">${ep.active ? "Pause" : "Enable"}</button>
                <button class="btn btn-secondary btn-sm" data-test="${ep.id}">Test</button>
                <button class="btn btn-danger btn-sm" data-del="${ep.id}">Delete</button>
              </td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Recent Deliveries</strong>
      <table>
        <thead><tr><th>Event</th><th>Invoice</th><th>Attempts</th><th>Status</th><th>Delivered</th><th>Action</th></tr></thead>
        <tbody>
          ${dels.length === 0 ? `<tr><td colspan="6" class="muted">No deliveries yet</td></tr>` : dels.map((d) => `
            <tr>
              <td class="mono small">${escapeHTML(d.event)}</td>
              <td class="mono small">${escapeHTML(d.invoice_id || "—")}</td>
              <td>${d.attempts}</td>
              <td class="mono small">${d.last_status ?? "—"} ${d.last_error ? `<span class="muted">(${escapeHTML(d.last_error)})</span>` : ""}</td>
              <td class="small muted">${escapeHTML(formatTime(d.delivered_at))}</td>
              <td>${d.delivered_at ? `<span class="badge badge-ok">Done</span>` : `<button class="btn btn-secondary btn-sm" data-retry-del="${d.id}">Retry</button>`}</td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>
  `;

  document.getElementById("add-wh-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const url = new FormData(e.target).get("url");
    try {
      const created = await apiFetch("/admin/api/webhooks", { method: "POST", body: { url } });
      showFlash("warn", `Endpoint signing secret (shown once): <strong class="mono break-all">${escapeHTML(created.secret)}</strong>`);
      renderWebhooks();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });

  contentEl.querySelectorAll("[data-toggle]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/webhooks/${b.dataset.toggle}/toggle`, { method: "POST" });
      renderWebhooks();
    };
  });
  contentEl.querySelectorAll("[data-test]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/webhooks/${b.dataset.test}/test`, { method: "POST" });
      showFlash("ok", "Enqueued webhook.test event.");
      renderWebhooks();
    };
  });
  contentEl.querySelectorAll("[data-del]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/webhooks/${b.dataset.del}`, { method: "DELETE" });
      renderWebhooks();
    };
  });
  contentEl.querySelectorAll("[data-retry-del]").forEach((b) => {
    b.onclick = async () => {
      try {
        await apiFetch(`/admin/api/deliveries/${b.dataset.retryDel}/retry`, { method: "POST" });
        showFlash("ok", "Delivery queued for immediate retry.");
        setTimeout(() => renderWebhooks(), 600);
      } catch (err) {
        showFlash("err", escapeHTML(err.message));
      }
    };
  });
}

// --- Send / Payouts ---------------------------------------------------------

async function renderSend() {
  const payouts = await apiFetch("/admin/api/payouts?limit=30");
  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Send BNT (Manual Payout / Refund)</strong>
      <form id="send-form" class="grid-2">
        <div class="field" style="grid-column: 1 / -1;"><label>Recipient Address</label><input name="address" placeholder="ADDRESS..." required /></div>
        <div class="field"><label>Amount (BNT)</label><input name="amount_bnt" placeholder="1.25" required /></div>
        <div class="field"><label>Memo (optional)</label><input name="memo" placeholder="refund #42" /></div>
        <div style="grid-column: 1 / -1;"><button class="btn" type="submit">Send BNT</button></div>
      </form>
    </div>

    <div class="card">
      <div class="row" style="margin-bottom: 10px;">
        <strong>Payout History</strong>
        <a class="btn btn-secondary btn-sm" href="/admin/api/payouts/export.csv">Export CSV</a>
      </div>
      <table>
        <thead><tr><th>ID</th><th>Amount</th><th>Recipient</th><th>TxID / Error</th><th>Time</th></tr></thead>
        <tbody>
          ${payouts.length === 0 ? `<tr><td colspan="5" class="muted">No payouts yet</td></tr>` : payouts.map((p) => `
            <tr>
              <td class="mono">${p.id}</td>
              <td class="mono">${formatBNT(p.amount_atomic)} BNT</td>
              <td class="mono small">${escapeHTML(shortStr(p.address, 10, 8))}</td>
              <td class="mono small">${p.txid
                ? `<a href="${explorerTxURL(p.txid)}" target="_blank">${escapeHTML(shortStr(p.txid, 10, 8))}</a>`
                : `<span class="badge badge-err">${escapeHTML(p.error || "failed")}</span>`}</td>
              <td class="small muted">${escapeHTML(formatTime(p.created_at))}</td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>
  `;

  document.getElementById("send-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const body = { address: fd.get("address"), amount_bnt: fd.get("amount_bnt") };
    if (fd.get("memo")) body.memo = fd.get("memo");
    try {
      const res = await apiFetch("/admin/api/send", { method: "POST", body });
      showFlash("ok", `Sent! TxID: <a class="mono" href="${escapeHTML(res.tx_url)}" target="_blank">${escapeHTML(res.txid)}</a>`);
      renderSend();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });
}

// --- API Keys ---------------------------------------------------------------

async function renderKeys() {
  const keys = await apiFetch("/admin/api/keys");
  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:10px;">Generate API Key</strong>
      <form id="add-key-form" class="grid-2">
        <div class="field"><label>Name</label><input name="name" placeholder="my-shop-backend" required /></div>
        <div class="field">
          <label>Kind (isolated scopes)</label>
          <select name="kind">
            <option value="merchant">merchant (invoices)</option>
            <option value="payouts">payouts (send BNT)</option>
            <option value="auth">auth (wallet sign-in)</option>
          </select>
        </div>
        <div style="grid-column: 1 / -1;"><button class="btn" type="submit">Generate Key</button></div>
      </form>
    </div>

    <div class="card">
      <strong style="display:block;margin-bottom:10px;">API Keys</strong>
      <table>
        <thead><tr><th>Kind</th><th>Name</th><th>Prefix</th><th>Last Used</th><th>Status</th><th>Action</th></tr></thead>
        <tbody>
          ${keys.length === 0 ? `<tr><td colspan="6" class="muted">No keys</td></tr>` : keys.map((k) => `
            <tr>
              <td class="mono">${escapeHTML(k.kind)}</td>
              <td>${escapeHTML(k.name)}</td>
              <td class="mono small">${escapeHTML(k.prefix)}…</td>
              <td class="small muted">${escapeHTML(formatTime(k.last_used_at))}</td>
              <td><span class="badge badge-${k.revoked_at ? "err" : "ok"}">${k.revoked_at ? "Revoked" : "Active"}</span></td>
              <td>${k.revoked_at ? "—" : `<button class="btn btn-danger btn-sm" data-revoke="${k.id}">Revoke</button>`}</td>
            </tr>`).join("")}
        </tbody>
      </table>
    </div>
  `;

  document.getElementById("add-key-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      const res = await apiFetch("/admin/api/keys", {
        method: "POST",
        body: { name: fd.get("name"), kind: fd.get("kind") },
      });
      showFlash("warn", `New API key (shown once — store it now): <strong class="mono break-all">${escapeHTML(res.key)}</strong>`);
      renderKeys();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });

  contentEl.querySelectorAll("[data-revoke]").forEach((b) => {
    b.onclick = async () => {
      await apiFetch(`/admin/api/keys/${b.dataset.revoke}/revoke`, { method: "POST" });
      showFlash("ok", "API key revoked.");
      renderKeys();
    };
  });
}

// --- Settings ---------------------------------------------------------------

async function renderSettings() {
  const s = await apiFetch("/admin/api/settings");
  contentEl.innerHTML = `
    <div class="card">
      <strong style="display:block;margin-bottom:12px;">Gateway Settings</strong>
      <form id="settings-form" class="grid-2">
        <div class="field">
          <label>Confirmations Required (1–20)</label>
          <input name="confirmations_required" type="number" min="1" max="20" value="${escapeHTML(s.confirmations_required || "10")}" required />
        </div>
        <div class="field">
          <label>Default Expiry (minutes, 1–10080)</label>
          <input name="expiry_minutes" type="number" min="1" max="10080" value="${escapeHTML(s.expiry_minutes || "60")}" required />
        </div>
        <div class="field">
          <label>Amount Fallback Matching</label>
          <select name="amount_fallback_matching">
            <option value="0" ${s.amount_fallback_matching === "0" ? "selected" : ""}>Disabled (memo-only)</option>
            <option value="1" ${s.amount_fallback_matching === "1" ? "selected" : ""}>Enabled (exact-amount fallback)</option>
          </select>
        </div>
        <div class="field">
          <label>Display Handle (e.g. $shop, optional)</label>
          <input name="display_handle" value="${escapeHTML(s.display_handle || "")}" placeholder="$myshop" />
        </div>
        <div style="grid-column: 1 / -1;"><button class="btn" type="submit">Save Settings</button></div>
      </form>
    </div>
  `;

  document.getElementById("settings-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      await apiFetch("/admin/api/settings", {
        method: "PATCH",
        body: {
          confirmations_required: Number(fd.get("confirmations_required")),
          expiry_minutes: Number(fd.get("expiry_minutes")),
          amount_fallback_matching: Number(fd.get("amount_fallback_matching")),
          display_handle: String(fd.get("display_handle") || "").trim(),
        },
      });
      showFlash("ok", "Settings saved.");
      renderSettings();
    } catch (err) {
      showFlash("err", escapeHTML(err.message));
    }
  });
}

checkAuth();
