package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/mufalito/oalgopay/internal/auth"
)

var handleRE = regexp.MustCompile(`^\$[A-Za-z0-9_.-]{1,64}$`)

func (s *Server) handleSetupState(w http.ResponseWriter, r *http.Request) {
	if !s.isSetupMode() {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	cfg := s.getConfig()
	confirmations, _ := s.store.GetSetting("confirmations_required", "10")
	expiry, _ := s.store.GetSetting("expiry_minutes", "60")
	displayHandle, _ := s.store.GetSetting("display_handle", "")

	writeJSON(w, http.StatusOK, map[string]any{
		"api_base":               cfg.APIBase,
		"datadir":                cfg.DataDirCore,
		"public_base_url":        s.publicBaseURL(r),
		"suggest_password":       randomHex(8),
		"suggest_token":          randomHex(24),
		"confirmations_required": confirmations,
		"expiry_minutes":         expiry,
		"display_handle":         displayHandle,
	})
}

// handleSetupCheck tests connectivity to Blocknet core and wallet status.
// SETUP MODE ONLY — returns 404 once configured so it cannot be abused as an
// unauthenticated api.cookie exfiltration primitive.
func (s *Server) handleSetupCheck(w http.ResponseWriter, r *http.Request) {
	if !s.isSetupMode() {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	apiBase := strings.TrimRight(strings.TrimSpace(r.URL.Query().Get("api_base")), "/")
	datadir := strings.TrimSpace(r.URL.Query().Get("datadir"))

	type checkRow struct {
		OK bool   `json:"ok"`
		K  string `json:"k"`
		V  string `json:"v"`
	}
	var rows []checkRow
	if !strings.HasPrefix(apiBase, "http://") && !strings.HasPrefix(apiBase, "https://") {
		rows = append(rows, checkRow{OK: false, K: "Core API", V: "address must start with http://"})
		writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "wallet_loaded": false})
		return
	}

	client := s.newClient(apiBase, datadir)
	if st, err := client.GetStatus(r.Context()); err == nil {
		rows = append(rows, checkRow{
			OK: true,
			K:  "Core API",
			V:  fmt.Sprintf("connected · height %d · %d peers", st.ChainHeight, st.Peers),
		})
	} else {
		rows = append(rows, checkRow{OK: false, K: "Core API", V: err.Error()})
	}

	walletLoaded := false
	if addr, err := client.WalletAddress(r.Context()); err == nil {
		walletLoaded = true
		preview := addr
		if len(preview) > 20 {
			preview = preview[:20] + "…"
		}
		rows = append(rows, checkRow{OK: true, K: "Wallet", V: "loaded + unlocked · " + preview})
	} else {
		msg := err.Error()
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "locked") {
			rows = append(rows, checkRow{OK: false, K: "Wallet", V: "loaded but LOCKED — unlock it, payments can't be watched"})
		} else if strings.Contains(lower, "no wallet loaded") {
			rows = append(rows, checkRow{OK: false, K: "Wallet", V: "no wallet loaded — load it on the core to accept payments"})
		} else {
			rows = append(rows, checkRow{OK: false, K: "Wallet", V: msg})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "wallet_loaded": walletLoaded})
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if !s.isSetupMode() {
		writeError(w, http.StatusConflict, "setup already completed")
		return
	}

	var req struct {
		AdminPassword         string `json:"admin_password"`
		APIToken              string `json:"api_token"`
		PayoutAPIKey          string `json:"payout_api_key"`
		APIBase               string `json:"api_base"`
		DataDirCore           string `json:"datadir"`
		PublicBaseURL         string `json:"public_base_url"`
		DisplayHandle         string `json:"display_handle"`
		WebhookURL            string `json:"webhook_url"`
		WalletPath            string `json:"wallet_path"`
		WalletPassword        string `json:"wallet_password"`
		ConfirmationsRequired int    `json:"confirmations_required"`
		ExpiryMinutes         int    `json:"expiry_minutes"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}

	if req.ConfirmationsRequired == 0 {
		req.ConfirmationsRequired = 10
	}
	if req.ExpiryMinutes == 0 {
		req.ExpiryMinutes = 60
	}

	adminPw := strings.TrimSpace(req.AdminPassword)
	apiToken := strings.TrimSpace(req.APIToken)
	payoutKey := strings.TrimSpace(req.PayoutAPIKey)
	apiBase := strings.TrimRight(strings.TrimSpace(req.APIBase), "/")
	datadir := strings.TrimSpace(req.DataDirCore)
	publicBase := strings.TrimRight(strings.TrimSpace(req.PublicBaseURL), "/")
	displayHandle := strings.TrimSpace(req.DisplayHandle)
	webhookURL := strings.TrimSpace(req.WebhookURL)
	walletPath := strings.TrimSpace(req.WalletPath)

	var errs []string
	if len(adminPw) < 8 {
		errs = append(errs, "admin password must be at least 8 characters")
	}
	if len(apiToken) < 16 {
		errs = append(errs, "API token must be at least 16 characters")
	}
	if !strings.HasPrefix(apiBase, "http://") && !strings.HasPrefix(apiBase, "https://") {
		errs = append(errs, "core API address must start with http:// or https://")
	}
	if datadir == "" {
		errs = append(errs, "core data directory is required (where api.cookie lives)")
	}
	if publicBase != "" && !strings.HasPrefix(publicBase, "http://") && !strings.HasPrefix(publicBase, "https://") {
		errs = append(errs, "public base URL must start with http:// or https://")
	}
	if displayHandle != "" && !handleRE.MatchString(displayHandle) {
		errs = append(errs, "display handle must look like $name (or be left blank)")
	}
	if webhookURL != "" && !strings.HasPrefix(webhookURL, "http://") && !strings.HasPrefix(webhookURL, "https://") {
		errs = append(errs, "webhook URL must start with http:// or https://")
	}
	if req.ConfirmationsRequired < 1 || req.ConfirmationsRequired > 20 {
		errs = append(errs, "confirmations required must be 1–20")
	}
	if req.ExpiryMinutes < 1 || req.ExpiryMinutes > 10080 {
		errs = append(errs, "expiry minutes must be 1–10080")
	}
	if len(errs) > 0 {
		writeError(w, http.StatusUnprocessableEntity, strings.Join(errs, "; "))
		return
	}

	hashedPw, err := auth.HashPassword(adminPw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to hash admin password")
		return
	}

	if publicBase == "" {
		publicBase = s.publicBaseURL(r)
	}

	s.cfgMu.Lock()
	s.cfg.APIBase = apiBase
	s.cfg.DataDirCore = datadir
	s.cfg.AdminPassword = hashedPw
	s.cfg.APIToken = apiToken
	s.cfg.PayoutAPIKey = payoutKey
	s.cfg.PublicBaseURL = publicBase
	s.cfg.SetupMode = false
	cfgSnapshot := *s.cfg
	s.cfgMu.Unlock()

	if err := cfgSnapshot.Save(); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save config.json: "+err.Error())
		return
	}
	if secret, err := cfgSnapshot.EnsureDataDir(); err == nil {
		s.cfgMu.Lock()
		s.sessionSecret = secret
		s.cfgMu.Unlock()
	}

	newClient := s.newClient(apiBase, datadir)
	s.watcher.SetClient(newClient)

	_ = s.store.SetSetting("confirmations_required", strconv.Itoa(req.ConfirmationsRequired))
	_ = s.store.SetSetting("expiry_minutes", strconv.Itoa(req.ExpiryMinutes))
	_ = s.store.SetSetting("display_handle", displayHandle)

	var webhookSecret string
	if webhookURL != "" {
		webhookSecret = randomHex(32)
		_, _ = s.store.CreateWebhookEndpoint(webhookURL, webhookSecret)
	}
	_ = s.store.SeedAPIKeys(apiToken, payoutKey, true)

	walletNote := ""
	walletFailed := false
	if walletPath != "" && req.WalletPassword != "" {
		res, err := newClient.WalletLoad(r.Context(), walletPath, req.WalletPassword)
		if err != nil {
			walletNote = "Wallet NOT loaded — " + err.Error()
			walletFailed = true
		} else {
			walletNote = "Wallet " + res + " on the core."
		}
	} else if walletPath != "" || req.WalletPassword != "" {
		walletNote = "Wallet NOT loaded — both file and password are required."
		walletFailed = true
	}

	bindNote := ""
	if cfgSnapshot.EffectiveBind != "" && cfgSnapshot.EffectiveBind != cfgSnapshot.Host {
		bindNote = fmt.Sprintf("Currently listening on %s only — restart the gateway to listen on %s.",
			cfgSnapshot.EffectiveBind, cfgSnapshot.Host)
	}

	// Auto-login the operator who just completed setup.
	tok := auth.MakeSessionToken(s.getSessionSecret())
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookie,
		Value:    tok,
		Path:     "/",
		MaxAge:   int(auth.SessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"wallet_note":    walletNote,
		"wallet_failed":  walletFailed,
		"bind_note":      bindNote,
		"webhook_secret": webhookSecret,
	})
}
