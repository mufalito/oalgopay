import { apiFetch, copyText, escapeHTML } from "/shared/api.js";

const resultEl = document.getElementById("setup-result");
const checkEl = document.getElementById("check-results");
const walletDetails = document.getElementById("wallet-details");

function randomHex(nBytes) {
  const arr = new Uint8Array(nBytes);
  crypto.getRandomValues(arr);
  return Array.from(arr, (b) => b.toString(16).padStart(2, "0")).join("");
}

async function runCheck() {
  const apiBase = document.getElementById("api_base").value;
  const datadir = document.getElementById("datadir").value;
  checkEl.innerHTML = `<div class="muted small">Checking core…</div>`;
  try {
    const res = await apiFetch(`/setup/api/check?api_base=${encodeURIComponent(apiBase)}&datadir=${encodeURIComponent(datadir)}`);
    checkEl.innerHTML = (res.rows || [])
      .map((r) => `<div class="banner banner-${r.ok ? "ok" : "err"}" style="margin-bottom:6px;"><strong>${escapeHTML(r.k)}:</strong> ${escapeHTML(r.v)}</div>`)
      .join("");
    walletDetails.open = !res.wallet_loaded;
  } catch (err) {
    checkEl.innerHTML = `<div class="banner banner-err">${escapeHTML(err.message)}</div>`;
  }
}

async function init() {
  try {
    const state = await apiFetch("/setup/api/state");
    document.getElementById("api_base").value = state.api_base || "http://127.0.0.1:18512";
    document.getElementById("datadir").value = state.datadir || "data/blocknet";
    document.getElementById("public_base_url").value = state.public_base_url || "";
    document.getElementById("admin_password").value = state.suggest_password || "";
    document.getElementById("api_token").value = state.suggest_token || "";
    document.getElementById("confirmations_required").value = state.confirmations_required || "10";
    document.getElementById("expiry_minutes").value = state.expiry_minutes || "60";
    document.getElementById("display_handle").value = state.display_handle || "";
    await runCheck();
  } catch (err) {
    if (err.status === 404) {
      window.location.href = "/admin";
      return;
    }
    resultEl.innerHTML = `<div class="banner banner-err">${escapeHTML(err.message)}</div>`;
  }
}

document.getElementById("check-btn").addEventListener("click", runCheck);

document.getElementById("toggle-pw").addEventListener("click", (e) => {
  const inp = document.getElementById("admin_password");
  const show = inp.type === "password";
  inp.type = show ? "text" : "password";
  e.target.textContent = show ? "Hide" : "Show";
});

document.getElementById("copy-pw").addEventListener("click", (e) => {
  copyText(document.getElementById("admin_password").value, e.target);
});
document.getElementById("regen-pw").addEventListener("click", () => {
  document.getElementById("admin_password").value = randomHex(10);
});
document.getElementById("copy-tok").addEventListener("click", (e) => {
  copyText(document.getElementById("api_token").value, e.target);
});
document.getElementById("regen-tok").addEventListener("click", () => {
  document.getElementById("api_token").value = randomHex(24);
});

document.getElementById("setup-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  resultEl.innerHTML = "";
  const fd = new FormData(e.target);
  const body = {
    api_base: fd.get("api_base"),
    datadir: fd.get("datadir"),
    admin_password: fd.get("admin_password"),
    api_token: fd.get("api_token"),
    payout_api_key: fd.get("payout_api_key"),
    public_base_url: fd.get("public_base_url"),
    display_handle: fd.get("display_handle"),
    webhook_url: fd.get("webhook_url"),
    wallet_path: fd.get("wallet_path"),
    wallet_password: fd.get("wallet_password"),
    confirmations_required: Number(fd.get("confirmations_required")),
    expiry_minutes: Number(fd.get("expiry_minutes")),
  };
  try {
    const res = await apiFetch("/setup/api/complete", { method: "POST", body });
    const notes = [res.wallet_note, res.bind_note].filter(Boolean).join(" ");
    const whNote = res.webhook_secret
      ? `<div style="margin-top:8px;">Webhook signing secret (shown once): <strong class="mono break-all">${escapeHTML(res.webhook_secret)}</strong></div>`
      : "";
    document.getElementById("setup-form").classList.add("hidden");
    resultEl.innerHTML = `
      <div class="card">
        <div class="banner banner-${res.wallet_failed ? "warn" : "ok"}">
          <strong>Setup complete!</strong> ${escapeHTML(notes || "You are now signed in.")}
          ${whNote}
        </div>
        <div class="small muted" style="margin-bottom: 14px;">
          Your admin password has been hashed and saved to <span class="mono">config.json</span>.
          Make sure you saved your Merchant API token before continuing.
        </div>
        <a class="btn" href="/admin">Open Admin Panel</a>
      </div>`;
  } catch (err) {
    resultEl.innerHTML = `<div class="banner banner-err">${escapeHTML(err.message)}</div>`;
  }
});

init();
