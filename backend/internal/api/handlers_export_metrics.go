package api

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"time"

	"github.com/mufalito/oalgopay/internal/invoices"
)

func (s *Server) handleExportInvoicesCSV(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "" && !validStatuses[status] {
		writeError(w, http.StatusUnprocessableEntity, "invalid status filter")
		return
	}
	rows, err := s.store.ListInvoices(status, nil, 100000, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="oalgopay-invoices.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"id", "status", "amount_bnt", "amount_atomic", "paid_bnt", "paid_atomic",
		"label", "created_at", "confirmed_at", "expires_at", "late_payment", "overpaid",
	})
	for _, inv := range rows {
		label := ""
		if inv.Label != nil {
			label = *inv.Label
		}
		confirmedAt := ""
		if inv.ConfirmedAt != nil {
			confirmedAt = time.Unix(*inv.ConfirmedAt, 0).UTC().Format(time.RFC3339)
		}
		_ = cw.Write([]string{
			inv.ID,
			inv.Status,
			invoices.FormatBNT(inv.AmountAtomic),
			strconv.FormatInt(inv.AmountAtomic, 10),
			invoices.FormatBNT(inv.PaidAtomic),
			strconv.FormatInt(inv.PaidAtomic, 10),
			label,
			time.Unix(inv.CreatedAt, 0).UTC().Format(time.RFC3339),
			confirmedAt,
			time.Unix(inv.ExpiresAt, 0).UTC().Format(time.RFC3339),
			strconv.FormatBool(inv.LatePayment),
			strconv.FormatBool(inv.Overpaid),
		})
	}
	cw.Flush()
}

func (s *Server) handleExportPayoutsCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListPayouts(100000)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="oalgopay-payouts.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"id", "created_at", "address", "amount_bnt", "amount_atomic",
		"fee_bnt", "fee_atomic", "memo", "txid", "error",
	})
	for _, p := range rows {
		feeBNT, feeAtoms := "", ""
		if p.FeeAtomic != nil {
			feeBNT = invoices.FormatBNT(*p.FeeAtomic)
			feeAtoms = strconv.FormatInt(*p.FeeAtomic, 10)
		}
		memo, txid, errStr := "", "", ""
		if p.Memo != nil {
			memo = *p.Memo
		}
		if p.TxID != nil {
			txid = *p.TxID
		}
		if p.Error != nil {
			errStr = *p.Error
		}
		_ = cw.Write([]string{
			strconv.FormatInt(p.ID, 10),
			time.Unix(p.CreatedAt, 0).UTC().Format(time.RFC3339),
			p.Address,
			invoices.FormatBNT(p.AmountAtomic),
			strconv.FormatInt(p.AmountAtomic, 10),
			feeBNT,
			feeAtoms,
			memo,
			txid,
			errStr,
		})
	}
	cw.Flush()
}

func (s *Server) handleAdminRetryDelivery(w http.ResponseWriter, r *http.Request) {
	delID, err := strconv.ParseInt(r.PathValue("delivery_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid delivery id")
		return
	}
	ok, err := s.store.RetryDelivery(delID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !ok {
		writeError(w, http.StatusConflict, "delivery not found or already delivered")
		return
	}
	// Kick off an immediate delivery pass so the operator sees the result right away.
	if s.webhooks != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			s.webhooks.ProcessOnce(ctx)
		}()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminMetrics(w http.ResponseWriter, r *http.Request) {
	days := parseIntQuery(r.URL.Query().Get("days"), 14, 1, 90)
	m, err := s.store.GetMetrics(days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	var convRate float64
	if denom := m.ConfirmedCount + m.ExpiredCount; denom > 0 {
		convRate = float64(m.ConfirmedCount) * 100.0 / float64(denom)
	}
	var whSuccessRate float64 = 100.0
	if m.DeliveriesTotal > 0 {
		whSuccessRate = float64(m.DeliveriesSucceeded) * 100.0 / float64(m.DeliveriesTotal)
	}

	series := make([]map[string]any, 0, len(m.Series))
	for _, d := range m.Series {
		series = append(series, map[string]any{
			"date":            d.Date,
			"volume_atomic":   d.VolumeAtomic,
			"volume_bnt":      invoices.FormatBNT(d.VolumeAtomic),
			"confirmed_count": d.ConfirmedCount,
			"created_count":   d.CreatedCount,
			"payouts_atomic":  d.PayoutsAtomic,
			"payouts_bnt":     invoices.FormatBNT(d.PayoutsAtomic),
			"payouts_count":   d.PayoutsCount,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"days":                  days,
		"total_volume_atomic":   m.TotalVolumeAtomic,
		"total_volume_bnt":      invoices.FormatBNT(m.TotalVolumeAtomic),
		"volume_24h_atomic":     m.Volume24hAtomic,
		"volume_24h_bnt":        invoices.FormatBNT(m.Volume24hAtomic),
		"total_payouts_atomic":  m.TotalPayoutsAtomic,
		"total_payouts_bnt":     invoices.FormatBNT(m.TotalPayoutsAtomic),
		"confirmed_count":       m.ConfirmedCount,
		"expired_count":         m.ExpiredCount,
		"conversion_rate":       convRate,
		"deliveries_total":      m.DeliveriesTotal,
		"deliveries_succeeded":  m.DeliveriesSucceeded,
		"webhook_success_rate":  whSuccessRate,
		"series":                series,
	})
}
