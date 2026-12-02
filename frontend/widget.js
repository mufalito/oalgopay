// OalgoPay drop-in embeddable checkout widget (zero dependencies).
// Usage:
//   <script src="https://pay.yoursite.com/widget.js"></script>
//   <button data-oalgopay-invoice="INV-ABCDEFGH">Pay with BNT</button>
//   <button data-oalgopay-link="donate">Donate BNT</button>
//   or JS: OalgoPay.open("INV-ABCDEFGH", { onPaid: (ev) => ... })
//          OalgoPay.openLink("donate", { onPaid: (ev) => ... })
(function () {
  const scriptEl = document.currentScript;
  const origin = scriptEl && scriptEl.src ? new URL(scriptEl.src).origin : window.location.origin;

  let activeModal = null;

  function closeModal(cb) {
    if (!activeModal) return;
    const { overlay, onMsg, onKey } = activeModal;
    window.removeEventListener("message", onMsg);
    window.removeEventListener("keydown", onKey);
    overlay.remove();
    activeModal = null;
    if (typeof cb === "function") cb();
  }

  function openURL(url, opts = {}) {
    closeModal();

    const overlay = document.createElement("div");
    overlay.style.cssText =
      "position:fixed;inset:0;z-index:2147483647;background:rgba(0,0,0,0.72);" +
      "backdrop-filter:blur(4px);display:flex;align-items:center;justify-content:center;padding:16px;";

    const box = document.createElement("div");
    box.style.cssText =
      "position:relative;width:100%;max-width:460px;height:680px;max-height:92vh;" +
      "background:#0c0e12;border:1px solid #262b38;border-radius:14px;overflow:hidden;" +
      "box-shadow:0 24px 64px rgba(0,0,0,0.6);";

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.textContent = "×";
    closeBtn.setAttribute("aria-label", "Close checkout");
    closeBtn.style.cssText =
      "position:absolute;top:10px;right:12px;z-index:2;width:30px;height:30px;border-radius:50%;" +
      "border:1px solid #262b38;background:#1c202b;color:#eef1f6;font-size:18px;line-height:1;cursor:pointer;";
    closeBtn.onclick = () => closeModal(opts.onClose);

    const iframe = document.createElement("iframe");
    iframe.src = url;
    iframe.allow = "clipboard-write";
    iframe.style.cssText = "width:100%;height:100%;border:0;display:block;background:#0c0e12;";

    box.appendChild(closeBtn);
    box.appendChild(iframe);
    overlay.appendChild(box);
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) closeModal(opts.onClose);
    });

    const onKey = (e) => {
      if (e.key === "Escape") closeModal(opts.onClose);
    };
    const onMsg = (e) => {
      if (e.origin !== origin || !e.data || e.data.type !== "oalgopay:status") return;
      if (typeof opts.onStatus === "function") opts.onStatus(e.data);
      if (e.data.status === "confirmed" && typeof opts.onPaid === "function") {
        opts.onPaid(e.data);
      }
    };

    window.addEventListener("message", onMsg);
    window.addEventListener("keydown", onKey);
    document.body.appendChild(overlay);
    activeModal = { overlay, onMsg, onKey };
  }

  window.OalgoPay = {
    open(invoiceId, opts = {}) {
      openURL(`${origin}/pay/${encodeURIComponent(invoiceId)}?embed=1`, opts);
    },
    openLink(slug, opts = {}) {
      openURL(`${origin}/p/${encodeURIComponent(slug)}?embed=1`, opts);
    },
    close() {
      closeModal();
    },
  };

  document.addEventListener("click", (e) => {
    const invBtn = e.target.closest("[data-oalgopay-invoice]");
    if (invBtn) {
      e.preventDefault();
      window.OalgoPay.open(invBtn.getAttribute("data-oalgopay-invoice"));
      return;
    }
    const linkBtn = e.target.closest("[data-oalgopay-link]");
    if (linkBtn) {
      e.preventDefault();
      window.OalgoPay.openLink(linkBtn.getAttribute("data-oalgopay-link"));
    }
  });
})();
