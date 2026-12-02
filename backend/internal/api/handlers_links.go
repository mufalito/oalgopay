package api

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
)

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

type paymentLinkCreateRequest struct {
	Slug          string          `json:"slug"`
	Title         string          `json:"title"`
	Description   *string         `json:"description"`
	AmountBNT     FlexibleDecimal `json:"amount_bnt"`
	AmountAtomic  *int64          `json:"amount_atomic"`
	ExpiryMinutes *int            `json:"expiry_minutes"`
}

func (s *Server) serializePaymentLink(r *http.Request, pl *db.PaymentLink) map[string]any {
	var amountBNT *string
	if pl.AmountAtomic != nil {
		v := invoices.FormatBNT(*pl.AmountAtomic)
		amountBNT = &v
	}
	return map[string]any{
		"id":             pl.ID,
		"slug":           pl.Slug,
		"title":          pl.Title,
		"description":    pl.Description,
		"amount_atomic":  pl.AmountAtomic,
		"amount_bnt":     amountBNT,
		"open_amount":    pl.AmountAtomic == nil,
		"expiry_minutes": pl.ExpiryMinutes,
		"active":         pl.Active,
		"created_at":     pl.CreatedAt,
		"url":            s.publicBaseURL(r) + "/p/" + pl.Slug,
	}
}

func (s *Server) handleListPaymentLinks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.ListPaymentLinks()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, pl := range rows {
		out = append(out, s.serializePaymentLink(r, pl))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCreatePaymentLink(w http.ResponseWriter, r *http.Request) {
	var req paymentLinkCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body: "+err.Error())
		return
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug == "" {
		slug = randomHex(4)
	}
	if !slugRE.MatchString(slug) {
		writeError(w, http.StatusUnprocessableEntity, "slug must be 2–64 lowercase chars of a-z, 0-9, -, _")
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 120 {
		writeError(w, http.StatusUnprocessableEntity, "title is required (max 120 chars)")
		return
	}
	if req.Description != nil && len(*req.Description) > 500 {
		writeError(w, http.StatusUnprocessableEntity, "description must be at most 500 chars")
		return
	}
	if req.ExpiryMinutes != nil && (*req.ExpiryMinutes < 1 || *req.ExpiryMinutes > 10080) {
		writeError(w, http.StatusUnprocessableEntity, "expiry_minutes must be 1–10080")
		return
	}

	var amountAtomic *int64
	if req.AmountBNT.Set || req.AmountAtomic != nil {
		amt, err := resolveAmount(req.AmountBNT, req.AmountAtomic)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		amountAtomic = &amt
	}

	pl, err := s.store.CreatePaymentLink(&db.PaymentLink{
		Slug:          slug,
		Title:         title,
		Description:   req.Description,
		AmountAtomic:  amountAtomic,
		ExpiryMinutes: req.ExpiryMinutes,
	})
	if err != nil {
		if errors.Is(err, db.ErrDuplicateID) {
			writeError(w, http.StatusConflict, "payment link slug already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusCreated, s.serializePaymentLink(r, pl))
}

func (s *Server) handleTogglePaymentLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid payment link id")
		return
	}
	pl, err := s.store.GetPaymentLink(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if pl == nil {
		writeError(w, http.StatusNotFound, "payment link not found")
		return
	}
	newActive := !pl.Active
	if err := s.store.SetPaymentLinkActive(id, newActive); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "active": newActive})
}

func (s *Server) handleDeletePaymentLink(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid payment link id")
		return
	}
	pl, err := s.store.GetPaymentLink(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if pl == nil {
		writeError(w, http.StatusNotFound, "payment link not found")
		return
	}
	if err := s.store.DeletePaymentLink(id); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Public GET /p/{slug}/info
func (s *Server) handlePublicPaymentLinkInfo(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	pl, err := s.store.GetPaymentLinkBySlug(slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if pl == nil || !pl.Active {
		writeError(w, http.StatusNotFound, "payment link not found")
		return
	}
	writeJSON(w, http.StatusOK, s.serializePaymentLink(r, pl))
}

// Public POST /p/{slug}/checkout — instantiates a fresh INV-... invoice.
func (s *Server) handlePublicPaymentLinkCheckout(w http.ResponseWriter, r *http.Request) {
	slug := strings.ToLower(strings.TrimSpace(r.PathValue("slug")))
	pl, err := s.store.GetPaymentLinkBySlug(slug)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if pl == nil || !pl.Active {
		writeError(w, http.StatusNotFound, "payment link not found")
		return
	}

	var req struct {
		AmountBNT FlexibleDecimal `json:"amount_bnt"`
		Note      string          `json:"note"`
	}
	// Body is optional for fixed-amount links.
	if r.ContentLength != 0 {
		_ = decodeJSON(r, &req)
	}

	meta := map[string]any{"payment_link_slug": pl.Slug}
	if note := strings.TrimSpace(req.Note); note != "" {
		if len(note) > 200 {
			writeError(w, http.StatusUnprocessableEntity, "note must be at most 200 chars")
			return
		}
		meta["customer_note"] = note
	}

	label := pl.Title
	invReq := invoiceCreateRequest{
		Label:        &label,
		ExpiresInMin: pl.ExpiryMinutes,
		Metadata:     meta,
	}
	if pl.AmountAtomic != nil {
		amt := *pl.AmountAtomic
		invReq.AmountAtomic = &amt
	} else {
		if !req.AmountBNT.Set {
			writeError(w, http.StatusUnprocessableEntity, "amount_bnt is required for open-amount links")
			return
		}
		invReq.AmountBNT = req.AmountBNT
	}

	out, status, errMsg := s.createInvoiceService(r, invReq)
	if errMsg != "" {
		writeError(w, status, errMsg)
		return
	}
	writeJSON(w, status, out)
}
