import { apiFetch } from "/shared/api.js";

const parts = window.location.pathname.split("/").filter(Boolean);
const slug = parts[parts.length - 1];
const isEmbed = new URLSearchParams(window.location.search).get("embed") === "1";

if (isEmbed) {
  const wrap = document.querySelector(".pay-container");
  if (wrap) wrap.style.margin = "12px auto";
}

let linkInfo = null;

function showErr(msg) {
  const el = document.getElementById("error-box");
  el.textContent = msg;
  el.classList.remove("hidden");
}

async function init() {
  try {
    linkInfo = await apiFetch(`/p/${encodeURIComponent(slug)}/info`);
  } catch (err) {
    showErr(err.message || "Payment link not found");
    return;
  }

  document.getElementById("link-card").classList.remove("hidden");
  document.getElementById("link-title").textContent = linkInfo.title;
  document.getElementById("link-desc").textContent = linkInfo.description || "";
  document.title = `${linkInfo.title} — OalgoPay`;

  if (linkInfo.open_amount) {
    document.getElementById("open-amount-box").classList.remove("hidden");
    document.getElementById("custom-amount").required = true;
  } else {
    document.getElementById("fixed-amount-box").classList.remove("hidden");
    document.getElementById("fixed-amount").textContent = linkInfo.amount_bnt;
    document.getElementById("pay-btn").textContent = `Pay ${linkInfo.amount_bnt} BNT`;
  }
}

document.getElementById("link-card").addEventListener("submit", async (e) => {
  e.preventDefault();
  document.getElementById("error-box").classList.add("hidden");
  const btn = document.getElementById("pay-btn");
  btn.disabled = true;

  const body = {};
  if (linkInfo.open_amount) {
    body.amount_bnt = document.getElementById("custom-amount").value.trim();
  }
  const note = document.getElementById("customer-note").value.trim();
  if (note) body.note = note;

  try {
    const inv = await apiFetch(`/p/${encodeURIComponent(slug)}/checkout`, { method: "POST", body });
    const suffix = isEmbed ? "?embed=1" : "";
    window.location.href = `/pay/${encodeURIComponent(inv.id)}${suffix}`;
  } catch (err) {
    showErr(err.message);
    btn.disabled = false;
  }
});

init();
