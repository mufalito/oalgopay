package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
	"github.com/mufalito/oalgopay/internal/watcher"
)

var validStatuses = map[string]bool{
	"pending":   true,
	"seen":      true,
	"confirmed": true,
	"expired":   true,
	"cancelled": true,
}

type invoiceCreateRequest struct {
	AmountBNT    FlexibleDecimal `json:"amount_bnt"`
	AmountAtomic *int64          `json:"amount_atomic"`
	Label        *string         `json:"label"`
	ExpiresInMin *int            `json:"expires_in_min"`
	Metadata     map[string]any  `json:"metadata"`
}

func (s *Server) serializeInvoice(r *http.Request, inv *db.Invoice) invoices.InvoiceJSON {
	payments, _ := s.store.PaymentsForInvoice(inv.ID)
	settings, _ := s.store.GetSettings()
	addr, _ := s.store.GetSetting("last_known_address", "")
	return invoices.ToJSON(inv, payments, settings, s.publicBaseURL(r), addr, s.watcher.ChainHeight())
}

func (s *Server) createInvoiceService(r *http.Request, req invoiceCreateRequest) (*invoices.InvoiceJSON, int, string) {
	amountAtomic, err := resolveAmount(req.AmountBNT, req.AmountAtomic)
	if err != nil {
		return nil, http.StatusUnprocessableEntity, err.Error()
	}
	if req.Label != nil && len(*req.Label) > 200 {
		return nil, http.StatusUnprocessableEntity, "label must be at most 200 characters"
	}
	if req.ExpiresInMin != nil && (*req.ExpiresInMin < 1 || *req.ExpiresInMin > 10080) {
		return nil, http.StatusUnprocessableEntity, "expires_in_min must be 1–10080"
	}

	settings, _ := s.store.GetSettings()
	expiryMin := 60
	if v, ok := settings["expiry_minutes"]; ok {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			expiryMin = n
		}
	}
	if req.ExpiresInMin != nil {
		expiryMin = *req.ExpiresInMin
	}

	metaJSON := "{}"
	if req.Metadata != nil {
		if b, err := json.Marshal(req.Metadata); err == nil {
			metaJSON = string(b)
		}
	}

	now := time.Now().Unix()
	id := invoices.MintID()
	inv := &db.Invoice{
		ID:            id,
		CreatedAt:     now,
		CreatedHeight: s.watcher.ChainHeight(),
		ExpiresAt:     now + int64(expiryMin)*60,
		AmountAtomic:  amountAtomic,
		Memo:          id,
		Label:         req.Label,
		Metadata:      metaJSON,
		Status:        "pending",
		PaidAtomic:    0,
	}

	var insertErr error
	for i := 0; i < 5; i++ {
		insertErr = s.store.InsertInvoice(inv)
		if insertErr == nil {
			break
		}
		if errors.Is(insertErr, db.ErrDuplicateID) {
			id = invoices.MintID()
			inv.ID = id
			inv.Memo = id
			continue
		}
		return nil, http.StatusInternalServerError, "database error"
	}
	if insertErr != nil {
		return nil, http.StatusInternalServerError, "could not mint unique invoice id"
	}

	out := s.serializeInvoice(r, inv)
	return &out, http.StatusCreated, ""
}

func (s *Server) cancelInvoiceService(r *http.Request, invID string) (*invoices.InvoiceJSON, int, string) {
	inv, err := s.store.GetInvoice(invID)
	if err != nil {
		return nil, http.StatusInternalServerError, "database error"
	}
	if inv == nil {
		return nil, http.StatusNotFound, "invoice not found"
	}
	if !inv.IsCancellable() {
		return nil, http.StatusConflict, "cannot cancel invoice in status " + inv.Status
	}
	cancelled := "cancelled"
	if err := s.store.UpdateInvoice(invID, db.InvoiceUpdate{Status: &cancelled}); err != nil {
		return nil, http.StatusInternalServerError, "database error"
	}
	updated, _ := s.store.GetInvoice(invID)
	if updated == nil {
		return nil, http.StatusNotFound, "invoice not found"
	}
	s.publishInvoiceSSE(invID)
	out := s.serializeInvoice(r, updated)
	return &out, http.StatusOK, ""
}

func (s *Server) publishInvoiceSSE(invID string) {
	if s.broker == nil {
		return
	}
	inv, err := s.store.GetInvoice(invID)
	if err != nil || inv == nil {
		return
	}
	pays, _ := s.store.PaymentsForInvoice(invID)
	settings, _ := s.store.GetSettings()
	s.broker.Publish(invID, watcher.BuildPayStatus(inv, pays, settings, s.watcher.ChainHeight()))
}

func (s *Server) handleCreateInvoice(w http.ResponseWriter, r *http.Request) {
	var req invoiceCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body: "+err.Error())
		return
	}
	out, status, errMsg := s.createInvoiceService(r, req)
	if errMsg != "" {
		writeError(w, status, errMsg)
		return
	}
	writeJSON(w, status, out)
}

func (s *Server) handleListInvoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	if status != "" && !validStatuses[status] {
		writeError(w, http.StatusUnprocessableEntity, "invalid status filter")
		return
	}
	limit := parseIntQuery(q.Get("limit"), 50, 1, 200)
	offset := parseIntQuery(q.Get("offset"), 0, 0, 1_000_000)

	rows, err := s.store.ListInvoices(status, nil, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	list := make([]invoices.InvoiceJSON, 0, len(rows))
	for _, inv := range rows {
		list = append(list, s.serializeInvoice(r, inv))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invoices": list,
		"limit":    limit,
		"offset":   offset,
	})
}

func (s *Server) handleGetInvoice(w http.ResponseWriter, r *http.Request) {
	invID := r.PathValue("inv_id")
	inv, err := s.store.GetInvoice(invID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if inv == nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}
	writeJSON(w, http.StatusOK, s.serializeInvoice(r, inv))
}

func (s *Server) handleCancelInvoice(w http.ResponseWriter, r *http.Request) {
	invID := r.PathValue("inv_id")
	out, status, errMsg := s.cancelInvoiceService(r, invID)
	if errMsg != "" {
		writeError(w, status, errMsg)
		return
	}
	writeJSON(w, status, out)
}

func parseIntQuery(raw string, def, minVal, maxVal int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if n < minVal {
		return minVal
	}
	if n > maxVal {
		return maxVal
	}
	return n
}
