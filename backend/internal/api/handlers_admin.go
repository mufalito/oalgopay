package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mufalito/oalgopay/internal/auth"
	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
)

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if s.isSetupMode() {
		writeError(w, http.StatusForbidden, "setup required — open /setup")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}

	ipKey := "admin:" + s.extractClientIP(r)
	now := time.Now().Unix()
	if failures, err := s.store.CountRecentAuthFailures(ipKey, now-LockoutWindowS); err == nil && failures >= LockoutFailures {
		writeError(w, http.StatusTooManyRequests, "too many failed login attempts — retry in 15 minutes")
		return
	}

	expected := s.getConfig().AdminPassword
	if !auth.VerifyPassword(req.Password, expected) {
		_ = s.store.RecordAuthFailure(ipKey, now)
		writeError(w, http.StatusUnauthorized, "wrong password")
		return
	}
	_ = s.store.ClearAuthFailures(ipKey)

	tok := auth.MakeSessionToken(s.getSessionSecret())
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    tok,
		Path:     "/",
		MaxAge:   int(auth.SessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": s.isAdminRequest(r),
		"setup_mode":    s.isSetupMode(),
		"version":       s.getConfig().Version,
	})
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	snap := s.watcher.Snapshot()
	nodeErr := snap.NodeError
	if nodeErr == "" {
		nodeErr = "unreachable"
	}
	node := map[string]any{"ok": false, "error": nodeErr}

	client := s.watcher.Client()
	if st, err := client.GetStatus(r.Context()); err == nil {
		node = map[string]any{
			"ok":           true,
			"chain_height": st.ChainHeight,
			"height":       st.ChainHeight,
			"peers":        st.Peers,
			"syncing":      st.Syncing,
			"mempool_size": st.MempoolSize,
		}
	} else {
		node["error"] = err.Error()
	}

	addr, _ := s.store.GetSetting("last_known_address", "")
	wallet := map[string]any{
		"address": addr,
		"locked":  snap.WalletLocked,
	}
	if fetchedAddr, err := client.WalletAddress(r.Context()); err == nil {
		_ = s.store.SetSetting("last_known_address", fetchedAddr)
		wallet["address"] = fetchedAddr
		wallet["locked"] = false
	} else {
		var bErr *blocknet.Error
		if errors.As(err, &bErr) && bErr.Kind == "locked" {
			wallet["locked"] = true
		} else if strings.Contains(strings.ToLower(err.Error()), "no wallet loaded") {
			wallet["not_loaded"] = true
		} else {
			wallet["error"] = err.Error()
		}
	}

	if bal, err := client.WalletBalance(r.Context()); err == nil {
		wallet["balance"] = bal
	} else {
		wallet["balance"] = nil
	}

	settings, _ := s.store.GetSettings()
	var handleInfo any
	if h := settings["display_handle"]; h != "" {
		handleInfo = s.resolver.Resolve(r.Context(), h)
	}
	counts, _ := s.store.InvoiceStatusCounts()

	writeJSON(w, http.StatusOK, map[string]any{
		"node":        node,
		"wallet":      wallet,
		"handle_info": handleInfo,
		"counts":      counts,
	})
}

func (s *Server) handleAdminListInvoices(w http.ResponseWriter, r *http.Request) {
	s.handleListInvoices(w, r)
}

func (s *Server) handleAdminCreateInvoice(w http.ResponseWriter, r *http.Request) {
	s.handleCreateInvoice(w, r)
}

func (s *Server) handleAdminGetInvoice(w http.ResponseWriter, r *http.Request) {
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
	out := s.serializeInvoice(r, inv)
	dels, _ := s.store.DeliveriesForInvoice(invID)
	delList := make([]map[string]any, 0, len(dels))
	for _, d := range dels {
		delList = append(delList, map[string]any{
			"id":           d.ID,
			"event":        d.Event,
			"attempts":     d.Attempts,
			"last_status":  d.LastStatus,
			"last_error":   d.LastError,
			"delivered_at": d.DeliveredAt,
			"created_at":   d.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invoice":    out,
		"deliveries": delList,
	})
}

func (s *Server) handleAdminCancelInvoice(w http.ResponseWriter, r *http.Request) {
	s.handleCancelInvoice(w, r)
}

func (s *Server) handleAdminConfirmInvoice(w http.ResponseWriter, r *http.Request) {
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
	if inv.Status != "confirmed" && inv.Status != "cancelled" {
		meta := make(map[string]any)
		if inv.Metadata != "" {
			_ = json.Unmarshal([]byte(inv.Metadata), &meta)
		}
		now := time.Now().Unix()
		prev := inv.Status
		meta["manual_confirm"] = map[string]any{
			"at":              now,
			"previous_status": prev,
			"paid_atomic":     inv.PaidAtomic,
		}
		metaBytes, _ := json.Marshal(meta)
		metaStr := string(metaBytes)
		confirmed := "confirmed"
		if err := s.store.UpdateInvoice(invID, db.InvoiceUpdate{
			Status:      &confirmed,
			ConfirmedAt: &now,
			Metadata:    &metaStr,
		}); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if s.webhooks != nil {
			s.webhooks.EnqueueEvent("invoice.confirmed", &invID, &prev)
		}
		s.publishInvoiceSSE(invID)
		inv, _ = s.store.GetInvoice(invID)
	}
	writeJSON(w, http.StatusOK, s.serializeInvoice(r, inv))
}

func (s *Server) handleAdminResendWebhooks(w http.ResponseWriter, r *http.Request) {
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
	if s.webhooks != nil {
		st := inv.Status
		s.webhooks.EnqueueEvent("invoice.updated", &invID, &st)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListWebhooks(w http.ResponseWriter, r *http.Request) {
	eps, err := s.store.ListWebhookEndpoints(false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	out := make([]map[string]any, 0, len(eps))
	for _, ep := range eps {
		hint := ep.Secret
		if len(hint) > 4 {
			hint = hint[:4] + "…"
		}
		out = append(out, map[string]any{
			"id":          ep.ID,
			"url":         ep.URL,
			"active":      ep.Active,
			"created_at":  ep.CreatedAt,
			"secret_hint": hint,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminCreateWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	u := strings.TrimSpace(req.URL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		writeError(w, http.StatusUnprocessableEntity, "url must be an http(s) URL")
		return
	}
	secret := randomHex(32)
	ep, err := s.store.CreateWebhookEndpoint(u, secret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":     ep.ID,
		"url":    ep.URL,
		"active": true,
		"secret": secret,
	})
}

func (s *Server) handleAdminToggleWebhook(w http.ResponseWriter, r *http.Request) {
	epID, err := strconv.ParseInt(r.PathValue("ep_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid endpoint id")
		return
	}
	ep, err := s.store.GetWebhookEndpoint(epID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if ep == nil {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	newActive := !ep.Active
	if err := s.store.SetWebhookEndpointActive(epID, newActive); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": epID, "active": newActive})
}

func (s *Server) handleAdminTestWebhook(w http.ResponseWriter, r *http.Request) {
	epID, err := strconv.ParseInt(r.PathValue("ep_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid endpoint id")
		return
	}
	ep, err := s.store.GetWebhookEndpoint(epID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if ep == nil {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	if s.webhooks != nil {
		s.webhooks.EnqueueEvent("webhook.test", nil, nil)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	epID, err := strconv.ParseInt(r.PathValue("ep_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid endpoint id")
		return
	}
	ep, err := s.store.GetWebhookEndpoint(epID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if ep == nil {
		writeError(w, http.StatusNotFound, "endpoint not found")
		return
	}
	if err := s.store.DeleteWebhookEndpoint(epID); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminListDeliveries(w http.ResponseWriter, r *http.Request) {
	limit := parseIntQuery(r.URL.Query().Get("limit"), 50, 1, 200)
	rows, err := s.store.ListDeliveries(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		d := row.Delivery
		out = append(out, map[string]any{
			"id":           d.ID,
			"endpoint_id":  d.EndpointID,
			"endpoint_url": row.EndpointURL,
			"event":        d.Event,
			"event_id":     d.EventID,
			"invoice_id":   d.InvoiceID,
			"attempts":     d.Attempts,
			"last_status":  d.LastStatus,
			"last_error":   d.LastError,
			"delivered_at": d.DeliveredAt,
			"created_at":   d.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAdminListKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.store.ListAPIKeys()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if keys == nil {
		keys = []*db.APIKey{}
	}
	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) handleAdminCreateKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	if req.Kind != "merchant" && req.Kind != "payouts" && req.Kind != "auth" {
		writeError(w, http.StatusUnprocessableEntity, "kind must be merchant, payouts or auth")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "unnamed"
	}
	fullKey := req.Kind + "_" + randomHex(24)
	row, err := s.store.CreateAPIKey(req.Kind, name, fullKey)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":    fullKey,
		"record": row,
	})
}

func (s *Server) handleAdminRevokeKey(w http.ResponseWriter, r *http.Request) {
	keyID, err := strconv.ParseInt(r.PathValue("key_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid key id")
		return
	}
	ok, err := s.store.RevokeAPIKey(keyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "api key not found or already revoked")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleAdminPatchSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	var errs []string
	toSave := make(map[string]string)

	for k, v := range body {
		switch k {
		case "confirmations_required":
			n, ok := asInt(v)
			if !ok || n < 1 || n > 20 {
				errs = append(errs, "invalid value for confirmations_required")
			} else {
				toSave[k] = strconv.Itoa(n)
			}
		case "expiry_minutes":
			n, ok := asInt(v)
			if !ok || n < 1 || n > 10080 {
				errs = append(errs, "invalid value for expiry_minutes")
			} else {
				toSave[k] = strconv.Itoa(n)
			}
		case "amount_fallback_matching":
			n, ok := asInt(v)
			if !ok || (n != 0 && n != 1) {
				errs = append(errs, "invalid value for amount_fallback_matching")
			} else {
				toSave[k] = strconv.Itoa(n)
			}
		case "display_handle":
			str, ok := v.(string)
			if !ok || (str != "" && (!strings.HasPrefix(str, "$") || len(str) <= 1)) {
				errs = append(errs, "invalid value for display_handle")
			} else {
				toSave[k] = str
			}
		default:
			errs = append(errs, "unknown setting "+k)
		}
	}
	if len(errs) > 0 {
		writeError(w, http.StatusUnprocessableEntity, strings.Join(errs, "; "))
		return
	}
	for k, v := range toSave {
		if err := s.store.SetSetting(k, v); err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
	}
	settings, _ := s.store.GetSettings()
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleAdminSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address      string          `json:"address"`
		AmountBNT    FlexibleDecimal `json:"amount_bnt"`
		AmountAtomic *int64          `json:"amount_atomic"`
		Memo         *string         `json:"memo"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	addr := strings.TrimSpace(req.Address)
	if len(addr) < 8 {
		writeError(w, http.StatusUnprocessableEntity, "address must be at least 8 characters")
		return
	}
	if req.Memo != nil && len(*req.Memo) > 200 {
		writeError(w, http.StatusUnprocessableEntity, "memo must be at most 200 characters")
		return
	}
	amountAtomic, err := resolveAmount(req.AmountBNT, req.AmountAtomic)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	key := randomHex(16)
	recipient := blocknet.SendRecipient{Address: addr, Amount: amountAtomic}
	if req.Memo != nil && *req.Memo != "" {
		recipient.MemoText = *req.Memo
	}

	sent, err := s.watcher.Client().Send(r.Context(), []blocknet.SendRecipient{recipient}, key)
	if err != nil {
		errMsg := err.Error()
		_ = s.store.InsertPayout(&db.Payout{
			CreatedAt:      time.Now().Unix(),
			Address:        addr,
			AmountAtomic:   amountAtomic,
			Memo:           req.Memo,
			IdempotencyKey: key,
			Error:          &errMsg,
		})
		writeError(w, http.StatusUnprocessableEntity, "core rejected: "+errMsg)
		return
	}

	txid := sent.TxID
	_ = s.store.InsertPayout(&db.Payout{
		CreatedAt:      time.Now().Unix(),
		Address:        addr,
		AmountAtomic:   amountAtomic,
		Memo:           req.Memo,
		TxID:           &txid,
		FeeAtomic:      sent.Fee,
		IdempotencyKey: key,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"txid":          txid,
		"tx_url":        invoices.ExplorerTxURL(txid),
		"address":       addr,
		"amount_atomic": amountAtomic,
		"fee_atomic":    sent.Fee,
		"memo":          req.Memo,
	})
}

func (s *Server) handleAdminListPayouts(w http.ResponseWriter, r *http.Request) {
	s.handleListPayouts(w, r)
}

func (s *Server) handleAdminWalletLoad(w http.ResponseWriter, r *http.Request) {
	var req struct {
		WalletPath     string `json:"wallet_path"`
		WalletPassword string `json:"wallet_password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	path := strings.TrimSpace(req.WalletPath)
	if path == "" || req.WalletPassword == "" {
		writeError(w, http.StatusUnprocessableEntity, "wallet_path and wallet_password are both required")
		return
	}
	result, err := s.watcher.Client().WalletLoad(r.Context(), path, req.WalletPassword)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": result})
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	case float64:
		if x == float64(int(x)) {
			return int(x), true
		}
		return 0, false
	case int:
		return x, true
	case string:
		n, err := strconv.Atoi(x)
		return n, err == nil
	default:
		return 0, false
	}
}
