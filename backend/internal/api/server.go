package api

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/config"
	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/handle"
	"github.com/mufalito/oalgopay/internal/sse"
	"github.com/mufalito/oalgopay/internal/watcher"
	"github.com/mufalito/oalgopay/internal/webhooks"
)

type Server struct {
	cfgMu         sync.RWMutex
	cfg           *config.Config
	sessionSecret []byte

	store      *db.Store
	watcher    *watcher.Watcher
	webhooks   *webhooks.Dispatcher
	broker     *sse.Broker
	resolver   *handle.Resolver
	logger     *slog.Logger
	mux        *http.ServeMux
	newClient  func(apiBase, datadir string) blocknet.NodeClient
}

func NewServer(
	cfg *config.Config,
	sessionSecret []byte,
	store *db.Store,
	w *watcher.Watcher,
	wh *webhooks.Dispatcher,
	broker *sse.Broker,
	resolver *handle.Resolver,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	if resolver == nil {
		resolver = handle.NewResolver()
	}
	s := &Server{
		cfg:           cfg,
		sessionSecret: sessionSecret,
		store:         store,
		watcher:       w,
		webhooks:      wh,
		broker:        broker,
		resolver:      resolver,
		logger:        logger,
		mux:           http.NewServeMux(),
		newClient: func(apiBase, datadir string) blocknet.NodeClient {
			return blocknet.NewClient(apiBase, datadir, logger)
		},
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.withRecovery(s.withCORS(s.mux))
}

func (s *Server) getConfig() *config.Config {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	cp := *s.cfg
	return &cp
}

func (s *Server) isSetupMode() bool {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg.SetupMode
}

func (s *Server) getSessionSecret() []byte {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.sessionSecret
}

// PublicBaseURLValue returns the configured public_base_url safely across goroutines.
func (s *Server) PublicBaseURLValue() string {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg.PublicBaseURL
}

// DataDirCoreValue returns the configured Blocknet core datadir safely across goroutines.
func (s *Server) DataDirCoreValue() string {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg.DataDirCore
}

func (s *Server) publicBaseURL(r *http.Request) string {
	cfg := s.getConfig()
	if cfg.PublicBaseURL != "" {
		return strings.TrimRight(cfg.PublicBaseURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if r.Host != "" {
		return scheme + "://" + r.Host
	}
	return "http://localhost:8096"
}

func (s *Server) registerRoutes() {
	// Health & OpenAPI Docs
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /openapi.json", s.handleOpenAPISpec)
	s.mux.HandleFunc("GET /docs", s.handleDocs)

	// Merchant API (Bearer merchant key)
	s.mux.HandleFunc("POST /api/v1/invoices", s.requireAPIKey("merchant", s.handleCreateInvoice))
	s.mux.HandleFunc("GET /api/v1/invoices", s.requireAPIKey("merchant", s.handleListInvoices))
	s.mux.HandleFunc("GET /api/v1/invoices/export.csv", s.requireAPIKey("merchant", s.handleExportInvoicesCSV))
	s.mux.HandleFunc("GET /api/v1/invoices/{inv_id}", s.requireAPIKey("merchant", s.handleGetInvoice))
	s.mux.HandleFunc("POST /api/v1/invoices/{inv_id}/cancel", s.requireAPIKey("merchant", s.handleCancelInvoice))
	s.mux.HandleFunc("GET /api/v1/payment_links", s.requireAPIKey("merchant", s.handleListPaymentLinks))
	s.mux.HandleFunc("POST /api/v1/payment_links", s.requireAPIKey("merchant", s.handleCreatePaymentLink))
	s.mux.HandleFunc("DELETE /api/v1/payment_links/{id}", s.requireAPIKey("merchant", s.handleDeletePaymentLink))

	// Payouts API (Bearer payouts key)
	s.mux.HandleFunc("POST /api/v1/payouts", s.requireAPIKey("payouts", s.handleCreatePayout))
	s.mux.HandleFunc("GET /api/v1/payouts", s.requireAPIKey("payouts", s.handleListPayouts))
	s.mux.HandleFunc("GET /api/v1/payouts/{payout_id}", s.requireAPIKey("payouts", s.handleGetPayout))

	// Wallet Sign-in Verification API (Bearer auth key)
	s.mux.HandleFunc("POST /api/v1/auth/challenge", s.requireAPIKey("auth", s.handleAuthChallenge))
	s.mux.HandleFunc("POST /api/v1/auth/verify", s.requireAPIKey("auth", s.handleAuthVerify))

	// Public Pay API
	s.mux.HandleFunc("GET /pay/{inv_id}/info", s.handlePayInfo)
	s.mux.HandleFunc("GET /pay/{inv_id}/qr.svg", s.handlePayQR)
	s.mux.HandleFunc("GET /pay/{inv_id}/status", s.handlePayStatus)
	s.mux.HandleFunc("GET /pay/{inv_id}/events", s.handlePayEvents)
	s.mux.HandleFunc("GET /p/{slug}/info", s.handlePublicPaymentLinkInfo)
	s.mux.HandleFunc("POST /p/{slug}/checkout", s.handlePublicPaymentLinkCheckout)

	// Admin Session & JSON API
	s.mux.HandleFunc("POST /admin/login", s.handleAdminLogin)
	s.mux.HandleFunc("POST /admin/logout", s.handleAdminLogout)
	s.mux.HandleFunc("GET /admin/api/me", s.handleAdminMe)
	s.mux.HandleFunc("GET /admin/api/overview", s.requireAdmin(s.handleAdminOverview))
	s.mux.HandleFunc("GET /admin/api/metrics", s.requireAdmin(s.handleAdminMetrics))
	s.mux.HandleFunc("GET /admin/api/invoices", s.requireAdmin(s.handleAdminListInvoices))
	s.mux.HandleFunc("GET /admin/api/invoices/export.csv", s.requireAdmin(s.handleExportInvoicesCSV))
	s.mux.HandleFunc("POST /admin/api/invoices", s.requireAdmin(s.handleAdminCreateInvoice))
	s.mux.HandleFunc("GET /admin/api/invoices/{inv_id}", s.requireAdmin(s.handleAdminGetInvoice))
	s.mux.HandleFunc("POST /admin/api/invoices/{inv_id}/cancel", s.requireAdmin(s.handleAdminCancelInvoice))
	s.mux.HandleFunc("POST /admin/api/invoices/{inv_id}/confirm", s.requireAdmin(s.handleAdminConfirmInvoice))
	s.mux.HandleFunc("POST /admin/api/invoices/{inv_id}/resend", s.requireAdmin(s.handleAdminResendWebhooks))
	s.mux.HandleFunc("GET /admin/api/webhooks", s.requireAdmin(s.handleAdminListWebhooks))
	s.mux.HandleFunc("POST /admin/api/webhooks", s.requireAdmin(s.handleAdminCreateWebhook))
	s.mux.HandleFunc("POST /admin/api/webhooks/{ep_id}/toggle", s.requireAdmin(s.handleAdminToggleWebhook))
	s.mux.HandleFunc("POST /admin/api/webhooks/{ep_id}/test", s.requireAdmin(s.handleAdminTestWebhook))
	s.mux.HandleFunc("DELETE /admin/api/webhooks/{ep_id}", s.requireAdmin(s.handleAdminDeleteWebhook))
	s.mux.HandleFunc("GET /admin/api/deliveries", s.requireAdmin(s.handleAdminListDeliveries))
	s.mux.HandleFunc("POST /admin/api/deliveries/{delivery_id}/retry", s.requireAdmin(s.handleAdminRetryDelivery))
	s.mux.HandleFunc("GET /admin/api/keys", s.requireAdmin(s.handleAdminListKeys))
	s.mux.HandleFunc("POST /admin/api/keys", s.requireAdmin(s.handleAdminCreateKey))
	s.mux.HandleFunc("POST /admin/api/keys/{key_id}/revoke", s.requireAdmin(s.handleAdminRevokeKey))
	s.mux.HandleFunc("GET /admin/api/settings", s.requireAdmin(s.handleAdminGetSettings))
	s.mux.HandleFunc("PATCH /admin/api/settings", s.requireAdmin(s.handleAdminPatchSettings))
	s.mux.HandleFunc("POST /admin/api/send", s.requireAdmin(s.handleAdminSend))
	s.mux.HandleFunc("GET /admin/api/payouts", s.requireAdmin(s.handleAdminListPayouts))
	s.mux.HandleFunc("GET /admin/api/payouts/export.csv", s.requireAdmin(s.handleExportPayoutsCSV))
	s.mux.HandleFunc("POST /admin/api/wallet/load", s.requireAdmin(s.handleAdminWalletLoad))
	s.mux.HandleFunc("GET /admin/api/payment_links", s.requireAdmin(s.handleListPaymentLinks))
	s.mux.HandleFunc("POST /admin/api/payment_links", s.requireAdmin(s.handleCreatePaymentLink))
	s.mux.HandleFunc("POST /admin/api/payment_links/{id}/toggle", s.requireAdmin(s.handleTogglePaymentLink))
	s.mux.HandleFunc("DELETE /admin/api/payment_links/{id}", s.requireAdmin(s.handleDeletePaymentLink))

	// First-run Setup Wizard API (active only in setup mode)
	s.mux.HandleFunc("GET /setup/api/state", s.handleSetupState)
	s.mux.HandleFunc("GET /setup/api/check", s.handleSetupCheck)
	s.mux.HandleFunc("POST /setup/api/complete", s.handleSetupComplete)

	// Optional decoupled static frontend serving
	frontendDir := s.getConfig().FrontendDir
	if frontendDir != "" {
		if info, err := os.Stat(frontendDir); err == nil && info.IsDir() {
			s.registerFrontendRoutes(frontendDir)
		}
	}
}

func (s *Server) registerFrontendRoutes(dir string) {
	payHTML := filepath.Join(dir, "pay", "index.html")
	linkHTML := filepath.Join(dir, "link", "index.html")
	adminHTML := filepath.Join(dir, "admin", "index.html")
	setupHTML := filepath.Join(dir, "setup", "index.html")
	fs := http.FileServer(http.Dir(dir))

	s.mux.HandleFunc("GET /pay/{inv_id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("inv_id")
		if id == "pay.js" || id == "index.html" {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, payHTML)
	})
	s.mux.HandleFunc("GET /p/{slug}", func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if slug == "link.js" || slug == "index.html" {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, linkHTML)
	})

	serveAdmin := func(w http.ResponseWriter, r *http.Request) {
		if s.isSetupMode() {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		http.ServeFile(w, r, adminHTML)
	}
	s.mux.HandleFunc("GET /admin", serveAdmin)
	s.mux.HandleFunc("GET /admin/{$}", serveAdmin)

	serveSetup := func(w http.ResponseWriter, r *http.Request) {
		if !s.isSetupMode() {
			http.Redirect(w, r, "/admin", http.StatusFound)
			return
		}
		http.ServeFile(w, r, setupHTML)
	}
	s.mux.HandleFunc("GET /setup", serveSetup)
	s.mux.HandleFunc("GET /setup/{$}", serveSetup)

	s.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if s.isSetupMode() {
			http.Redirect(w, r, "/setup", http.StatusFound)
			return
		}
		http.Redirect(w, r, "/admin", http.StatusFound)
	})

	s.mux.Handle("GET /", fs)
}
