// Shared API helper for OalgoPay's decoupled frontend.
// Set window.OALGOPAY_API_BASE before loading if hosting frontend on a separate origin.
export const API_BASE = window.OALGOPAY_API_BASE || "";

export async function apiFetch(path, opts = {}) {
  const headers = Object.assign({}, opts.headers || {});
  if (opts.body && typeof opts.body === "object" && !(opts.body instanceof FormData)) {
    headers["Content-Type"] = "application/json";
    opts = { ...opts, body: JSON.stringify(opts.body) };
  }
  const res = await fetch(API_BASE + path, {
    credentials: "include",
    ...opts,
    headers,
  });
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { raw: text };
  }
  if (!res.ok) {
    const msg = data?.detail || data?.error || `HTTP ${res.status}`;
    const err = new Error(msg);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

export function formatBNT(atomic) {
  const atoms = Number(atomic || 0);
  if (atoms === 0) return "0";
  return (atoms / 1e8).toFixed(8).replace(/\.?0+$/, "");
}

export function formatTime(unix) {
  if (!unix) return "—";
  return new Date(unix * 1000).toLocaleString();
}

export function shortStr(s, head = 10, tail = 8) {
  if (!s || s.length <= head + tail + 3) return s || "";
  return `${s.slice(0, head)}…${s.slice(-tail)}`;
}

export function explorerTxURL(txid) {
  return `https://explorer.blocknetcrypto.com/tx/${txid}`;
}

export async function copyText(text, btn) {
  await navigator.clipboard.writeText(text);
  if (btn) {
    const orig = btn.textContent;
    btn.textContent = "Copied!";
    setTimeout(() => {
      btn.textContent = orig;
    }, 1400);
  }
}

export function escapeHTML(str) {
  return String(str ?? "").replace(/[&<>"']/g, (c) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[c]));
}
