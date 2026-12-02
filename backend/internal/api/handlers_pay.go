package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
	"github.com/mufalito/oalgopay/internal/watcher"
)

func (s *Server) getInvoiceOr404(w http.ResponseWriter, invID string) *db.Invoice {
	if !invoices.IsValidID(invID) {
		writeError(w, http.StatusNotFound, "invoice not found")
		return nil
	}
	inv, err := s.store.GetInvoice(invID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return nil
	}
	if inv == nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return nil
	}
	return inv
}

func (s *Server) handlePayInfo(w http.ResponseWriter, r *http.Request) {
	inv := s.getInvoiceOr404(w, r.PathValue("inv_id"))
	if inv == nil {
		return
	}
	settings, _ := s.store.GetSettings()
	address, _ := s.store.GetSetting("last_known_address", "")
	payments, _ := s.store.PaymentsForInvoice(inv.ID)
	handle := settings["display_handle"]
	display := address
	if handle != "" {
		display = handle
	}

	statusView := watcher.BuildPayStatus(inv, payments, settings, s.watcher.ChainHeight())
	writeJSON(w, http.StatusOK, map[string]any{
		"id":                     inv.ID,
		"status":                 inv.Status,
		"amount_atomic":          inv.AmountAtomic,
		"amount_bnt":             invoices.FormatBNT(inv.AmountAtomic),
		"amount_bnt_padded":      invoices.FormatBNTPadded(inv.AmountAtomic),
		"paid_atomic":            inv.PaidAtomic,
		"paid_bnt":               invoices.FormatBNT(inv.PaidAtomic),
		"memo":                   inv.Memo,
		"label":                  inv.Label,
		"expires_at":             inv.ExpiresAt,
		"late_payment":           inv.LatePayment,
		"overpaid":               inv.Overpaid,
		"underpaid":              inv.PaidAtomic > 0 && inv.PaidAtomic < inv.AmountAtomic,
		"confirmations_required": statusView["confirmations_required"],
		"confirmations":          statusView["confirmations"],
		"display":                display,
		"address":                address,
		"is_handle":              handle != "",
		"uri":                    invoices.InvoiceURI(address, inv.AmountAtomic, inv.Memo),
		"bntpay_url":             invoices.BNTPayURL(handle, address, inv.AmountAtomic, inv.Memo),
		"qr_url":                 "/pay/" + inv.ID + "/qr.svg",
		"payments":               statusView["payments"],
	})
}

func (s *Server) handlePayQR(w http.ResponseWriter, r *http.Request) {
	inv := s.getInvoiceOr404(w, r.PathValue("inv_id"))
	if inv == nil {
		return
	}
	address, _ := s.store.GetSetting("last_known_address", "")
	uri := invoices.InvoiceURI(address, inv.AmountAtomic, inv.Memo)
	svg, err := invoices.GenerateQRSVG(uri)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "qr generation failed")
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(svg)
}

func (s *Server) handlePayStatus(w http.ResponseWriter, r *http.Request) {
	inv := s.getInvoiceOr404(w, r.PathValue("inv_id"))
	if inv == nil {
		return
	}
	settings, _ := s.store.GetSettings()
	payments, _ := s.store.PaymentsForInvoice(inv.ID)
	writeJSON(w, http.StatusOK, watcher.BuildPayStatus(inv, payments, settings, s.watcher.ChainHeight()))
}

func (s *Server) handlePayEvents(w http.ResponseWriter, r *http.Request) {
	inv := s.getInvoiceOr404(w, r.PathValue("inv_id"))
	if inv == nil {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := s.broker.Subscribe(inv.ID)
	defer unsub()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: status\ndata: %s\n\n", msg)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}
