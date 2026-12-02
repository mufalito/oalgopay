package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/config"
	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/sse"
	"github.com/mufalito/oalgopay/internal/watcher"
	"github.com/mufalito/oalgopay/internal/webhooks"
)

type fakeNode struct {
	verifyFn func(addr, msg, sig string) (bool, error)
	sendFn   func(recipients []blocknet.SendRecipient, key string) (*blocknet.SendResponse, error)
	sendCnt  atomic.Int32
}

func (f *fakeNode) GetStatus(ctx context.Context) (*blocknet.StatusResponse, error) {
	return &blocknet.StatusResponse{ChainHeight: 1234, Peers: 8}, nil
}
func (f *fakeNode) VerifyMessage(ctx context.Context, addr, msg, sig string) (bool, error) {
	if f.verifyFn != nil {
		return f.verifyFn(addr, msg, sig)
	}
	return true, nil
}
func (f *fakeNode) WalletLoad(ctx context.Context, p, pw string) (string, error) {
	return "loaded", nil
}
func (f *fakeNode) WalletAddress(ctx context.Context) (string, error) {
	return "ADDRESS_GATEWAY_1234567890", nil
}
func (f *fakeNode) WalletBalance(ctx context.Context) (map[string]int64, error) {
	return map[string]int64{"total": 500_000_000, "spendable": 500_000_000}, nil
}
func (f *fakeNode) HistoryPage(ctx context.Context, limit, offset int) (*blocknet.HistoryPageResponse, error) {
	return &blocknet.HistoryPageResponse{}, nil
}
func (f *fakeNode) Send(ctx context.Context, recipients []blocknet.SendRecipient, key string) (*blocknet.SendResponse, error) {
	f.sendCnt.Add(1)
	if f.sendFn != nil {
		return f.sendFn(recipients, key)
	}
	fee := int64(69370)
	return &blocknet.SendResponse{TxID: "txid_abcdef1234567890", Fee: &fee}, nil
}
func (f *fakeNode) StreamEvents(ctx context.Context, onEvent func(string, map[string]any)) {
	<-ctx.Done()
}

func newTestServer(t *testing.T, setupMode bool) (*Server, *db.Store, *fakeNode) {
	t.Helper()
	tmp := t.TempDir()
	cfg := &config.Config{
		Host:          "127.0.0.1",
		Port:          8096,
		APIBase:       "http://127.0.0.1:18512",
		DataDirCore:   tmp,
		AdminPassword: "admin-secret-password",
		APIToken:      "merchant_token_1234567890",
		PublicBaseURL: "https://pay.example.com",
		DataDir:       tmp,
		ConfigPath:    filepath.Join(tmp, "config.json"),
		SetupMode:     setupMode,
		Version:       "1.0.0-test",
	}
	secret, err := cfg.EnsureDataDir()
	if err != nil {
		t.Fatalf("EnsureDataDir: %v", err)
	}
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	node := &fakeNode{}
	broker := sse.NewBroker()
	wh := webhooks.NewDispatcher(store, func() string { return cfg.PublicBaseURL }, func() int64 { return 1234 }, nil)
	w := watcher.New(store, node, wh, broker, func() string { return tmp }, "", nil)
	srv := NewServer(cfg, secret, store, w, wh, broker, nil, nil)
	srv.newClient = func(apiBase, datadir string) blocknet.NodeClient { return node }
	return srv, store, node
}

func doReq(t *testing.T, h http.Handler, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.RemoteAddr = "198.51.100.10:12345"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

// TestPayoutAPIContract verifies the HTTP status codes, auth isolation,
// and idempotency replay behavior of POST /api/v1/payouts.
func TestPayoutAPIContract(t *testing.T) {
	srv, store, node := newTestServer(t, false)
	h := srv.Handler()

	// 403 while no payouts key exists
	rr := doReq(t, h, "POST", "/api/v1/payouts", "any", map[string]any{
		"address": "ADDRESS_RECIPIENT_1234", "amount_bnt": "0.5", "idempotency_key": "payout:abc12345:20261202",
	})
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when disabled, got %d", rr.Code)
	}

	_, _ = store.CreateAPIKey("payouts", "worker", "payouts_test_key_123456")

	// 401 with wrong key
	rr = doReq(t, h, "POST", "/api/v1/payouts", "wrong_key", map[string]any{
		"address": "ADDRESS_RECIPIENT_1234", "amount_bnt": "0.5", "idempotency_key": "payout:abc12345:20261202",
	})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with bad key, got %d", rr.Code)
	}

	// 201 fresh send
	payload := map[string]any{
		"address":         "ADDRESS_RECIPIENT_1234",
		"amount_bnt":      "0.5",
		"memo":            "withdrawal #77",
		"idempotency_key": "payout:abc12345:20261202",
	}
	rr = doReq(t, h, "POST", "/api/v1/payouts", "payouts_test_key_123456", payload)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	var res1 map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &res1)
	if res1["txid"] != "txid_abcdef1234567890" || res1["replayed"] != false {
		t.Fatalf("unexpected fresh payout response: %+v", res1)
	}

	// 201 idempotent replay (must NOT call node.Send again)
	rr = doReq(t, h, "POST", "/api/v1/payouts", "payouts_test_key_123456", payload)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 on replay, got %d: %s", rr.Code, rr.Body.String())
	}
	var res2 map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &res2)
	if res2["replayed"] != true || res2["txid"] != "txid_abcdef1234567890" {
		t.Fatalf("unexpected replay response: %+v", res2)
	}
	if node.sendCnt.Load() != 1 {
		t.Fatalf("expected exactly 1 daemon send call, got %d", node.sendCnt.Load())
	}
}

// TestSigninAPIContract verifies challenge/verify status code mapping:
// 200 ok, 400 bad_challenge, 401 invalid, 422 bad_input, 429 locked, 503 infra (non-consuming).
func TestSigninAPIContract(t *testing.T) {
	srv, store, node := newTestServer(t, false)
	h := srv.Handler()
	_, _ = store.CreateAPIKey("auth", "signin-client", "auth_test_key_123456")

	// 1. Mint challenge -> 200
	rr := doReq(t, h, "POST", "/api/v1/auth/challenge", "auth_test_key_123456", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 challenge, got %d", rr.Code)
	}
	var ch struct {
		Nonce   string `json:"nonce"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &ch)
	if !strings.HasPrefix(ch.Message, "oalgopay:login:") {
		t.Fatalf("unexpected challenge message: %q", ch.Message)
	}

	sig := strings.Repeat("a", 128)
	addr := "ADDRESS_USER_12345678"

	// 2. Infra error -> 503, challenge NOT consumed!
	node.verifyFn = func(a, m, s string) (bool, error) {
		return false, &blocknet.Error{Message: "daemon down", Kind: "unreachable"}
	}
	rr = doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
		"nonce": ch.Nonce, "address": addr, "signature": sig,
	})
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on infra error, got %d", rr.Code)
	}

	// 3. Valid signature on SAME nonce -> 200
	node.verifyFn = func(a, m, s string) (bool, error) { return true, nil }
	rr = doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
		"nonce": ch.Nonce, "address": addr, "signature": sig,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid retry, got %d: %s", rr.Code, rr.Body.String())
	}

	// 4. Replaying same nonce -> 400
	rr = doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
		"nonce": ch.Nonce, "address": addr, "signature": sig,
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on replayed nonce, got %d", rr.Code)
	}

	// 5. Bad input bounds -> 422
	rr = doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
		"nonce": "short", "address": "a", "signature": "b",
	})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on bad input, got %d", rr.Code)
	}

	// 6. 5 invalid signatures -> 401 each, 6th -> 429 lockout
	node.verifyFn = func(a, m, s string) (bool, error) { return false, nil }
	for i := 0; i < 5; i++ {
		crr := doReq(t, h, "POST", "/api/v1/auth/challenge", "auth_test_key_123456", nil)
		var c2 struct{ Nonce string }
		_ = json.Unmarshal(crr.Body.Bytes(), &c2)
		vrr := doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
			"nonce": c2.Nonce, "address": addr, "signature": sig,
		})
		if vrr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, vrr.Code)
		}
	}
	rr = doReq(t, h, "POST", "/api/v1/auth/verify", "auth_test_key_123456", map[string]string{
		"nonce": "1234567890abcdef", "address": addr, "signature": sig,
	})
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout, got %d", rr.Code)
	}
}

func TestMerchantInvoiceAndPublicPayLifecycle(t *testing.T) {
	srv, store, _ := newTestServer(t, false)
	h := srv.Handler()
	_, _ = store.CreateAPIKey("merchant", "shop", "merchant_test_key_123456")

	// Create invoice
	rr := doReq(t, h, "POST", "/api/v1/invoices", "merchant_test_key_123456", map[string]any{
		"amount_bnt": "12.5",
		"label":      "Order #1",
		"metadata":   map[string]any{"order_id": 1},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create invoice: got %d: %s", rr.Code, rr.Body.String())
	}
	var inv map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &inv)
	invID := inv["id"].(string)

	// Public pay status & QR SVG
	rr = doReq(t, h, "GET", "/pay/"+invID+"/status", "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("pay status: got %d", rr.Code)
	}
	rr = doReq(t, h, "GET", "/pay/"+invID+"/qr.svg", "", nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("pay qr: got %d ct=%s", rr.Code, rr.Header().Get("Content-Type"))
	}

	// Cancel invoice -> 200, second cancel -> 409
	rr = doReq(t, h, "POST", "/api/v1/invoices/"+invID+"/cancel", "merchant_test_key_123456", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("cancel invoice: got %d", rr.Code)
	}
	rr = doReq(t, h, "POST", "/api/v1/invoices/"+invID+"/cancel", "merchant_test_key_123456", nil)
	if rr.Code != http.StatusConflict {
		t.Fatalf("second cancel: expected 409, got %d", rr.Code)
	}
}

func TestSetupModeLocksOutCheckAfterCompletion(t *testing.T) {
	srv, _, _ := newTestServer(t, true)
	h := srv.Handler()

	rr := doReq(t, h, "GET", "/setup/api/check?api_base=http://127.0.0.1:18512&datadir=/tmp", "", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 in setup mode, got %d", rr.Code)
	}

	rr = doReq(t, h, "POST", "/setup/api/complete", "", map[string]any{
		"admin_password":         "new-admin-password-123",
		"api_token":              "new-merchant-token-1234567890",
		"api_base":               "http://127.0.0.1:18512",
		"datadir":                "/tmp",
		"public_base_url":        "https://pay.example.com",
		"confirmations_required": 10,
		"expiry_minutes":         60,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("setup complete failed: %d %s", rr.Code, rr.Body.String())
	}

	// After setup, /setup/api/check MUST return 404.
	rr = doReq(t, h, "GET", "/setup/api/check?api_base=http://127.0.0.1:18512&datadir=/tmp", "", nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after setup completion, got %d", rr.Code)
	}
}

func TestConcurrentPayoutIdempotency(t *testing.T) {
	srv, store, node := newTestServer(t, false)
	h := srv.Handler()
	_, _ = store.CreateAPIKey("payouts", "worker", "payouts_race_key_123456")

	node.sendFn = func(recipients []blocknet.SendRecipient, key string) (*blocknet.SendResponse, error) {
		time.Sleep(20 * time.Millisecond)
		fee := int64(1000)
		return &blocknet.SendResponse{TxID: "tx_single_spend", Fee: &fee}, nil
	}

	payload := map[string]any{
		"address":         "ADDRESS_RACE_12345678",
		"amount_bnt":      "1.0",
		"idempotency_key": "payout:racekey:20261202",
	}

	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rr := doReq(t, h, "POST", "/api/v1/payouts", "payouts_race_key_123456", payload)
			codes[idx] = rr.Code
		}(i)
	}
	wg.Wait()

	if node.sendCnt.Load() != 1 {
		t.Fatalf("concurrent retries MUST NOT double-spend: got %d sends", node.sendCnt.Load())
	}
}

func TestAdminLoginRateLimitAndProxySpoofing(t *testing.T) {
	srv, _, _ := newTestServer(t, false)
	h := srv.Handler()

	// Even with rotating spoofed X-Forwarded-For headers, TrustProxyHeaders=false
	// must ignore them and lock out the real RemoteAddr after 5 failures.
	for i := 0; i < 5; i++ {
		var buf bytes.Buffer
		_ = json.NewEncoder(&buf).Encode(map[string]string{"password": "wrong-password"})
		req := httptest.NewRequest("POST", "/admin/login", &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		req.RemoteAddr = "198.51.100.77:5555"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rr.Code)
		}
	}

	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(map[string]string{"password": "admin-secret-password"})
	req := httptest.NewRequest("POST", "/admin/login", &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.RemoteAddr = "198.51.100.77:5555"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 lockout despite spoofed X-Forwarded-For, got %d", rr.Code)
	}
}

func TestPaymentLinksFixedAndOpenAmount(t *testing.T) {
	srv, store, _ := newTestServer(t, false)
	h := srv.Handler()
	_, _ = store.CreateAPIKey("merchant", "shop", "merchant_links_key_123456")

	// Fixed-amount link
	rr := doReq(t, h, "POST", "/api/v1/payment_links", "merchant_links_key_123456", map[string]any{
		"slug":       "vip-pass",
		"title":      "VIP Pass",
		"amount_bnt": "2.5",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create fixed link: got %d %s", rr.Code, rr.Body.String())
	}

	// Checkout instantiates a real 2.5 BNT invoice
	rr = doReq(t, h, "POST", "/p/vip-pass/checkout", "", map[string]any{"note": "alice@example.com"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("fixed link checkout: got %d %s", rr.Code, rr.Body.String())
	}
	var inv map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &inv)
	if inv["amount_bnt"] != "2.5" || !strings.HasPrefix(inv["id"].(string), "INV-") {
		t.Fatalf("unexpected checkout invoice: %+v", inv)
	}

	// Open-amount donation link
	rr = doReq(t, h, "POST", "/api/v1/payment_links", "merchant_links_key_123456", map[string]any{
		"slug":  "donate",
		"title": "Buy me a coffee",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create open link: got %d %s", rr.Code, rr.Body.String())
	}

	// Missing amount on open link -> 422
	rr = doReq(t, h, "POST", "/p/donate/checkout", "", map[string]any{})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("open link without amount: expected 422, got %d", rr.Code)
	}

	// Custom amount on open link -> 201
	rr = doReq(t, h, "POST", "/p/donate/checkout", "", map[string]any{"amount_bnt": "0.75"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("open link with amount: got %d %s", rr.Code, rr.Body.String())
	}
}

func TestCSVExportMetricsAndWebhookRetry(t *testing.T) {
	srv, store, _ := newTestServer(t, false)
	h := srv.Handler()
	_, _ = store.CreateAPIKey("merchant", "shop", "merchant_csv_key_123456")

	// Admin login to get session cookie
	loginRR := doReq(t, h, "POST", "/admin/login", "", map[string]string{"password": "admin-secret-password"})
	if loginRR.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d", loginRR.Code)
	}
	adminCookies := loginRR.Result().Cookies()
	doAdmin := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range adminCookies {
			req.AddCookie(c)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// Create + confirm an invoice
	invRR := doReq(t, h, "POST", "/api/v1/invoices", "merchant_csv_key_123456", map[string]any{"amount_bnt": "3.5", "label": "CSV Test"})
	var inv map[string]any
	_ = json.Unmarshal(invRR.Body.Bytes(), &inv)
	invID := inv["id"].(string)
	paid := int64(350_000_000)
	_ = store.UpdateInvoice(invID, db.InvoiceUpdate{PaidAtomic: &paid})
	if rr := doAdmin("POST", "/admin/api/invoices/"+invID+"/confirm", nil); rr.Code != http.StatusOK {
		t.Fatalf("confirm failed: %d", rr.Code)
	}

	// CSV export (merchant + admin)
	csvRR := doReq(t, h, "GET", "/api/v1/invoices/export.csv", "merchant_csv_key_123456", nil)
	if csvRR.Code != http.StatusOK || !strings.Contains(csvRR.Body.String(), invID+",confirmed,3.5") {
		t.Fatalf("unexpected invoices csv: %d %s", csvRR.Code, csvRR.Body.String())
	}
	payCSV := doAdmin("GET", "/admin/api/payouts/export.csv", nil)
	if payCSV.Code != http.StatusOK || !strings.HasPrefix(payCSV.Body.String(), "id,created_at,address") {
		t.Fatalf("unexpected payouts csv: %d %s", payCSV.Code, payCSV.Body.String())
	}

	// Metrics API
	mRR := doAdmin("GET", "/admin/api/metrics?days=7", nil)
	if mRR.Code != http.StatusOK {
		t.Fatalf("metrics failed: %d", mRR.Code)
	}
	var metrics map[string]any
	_ = json.Unmarshal(mRR.Body.Bytes(), &metrics)
	if metrics["total_volume_bnt"] != "3.5" || len(metrics["series"].([]any)) != 7 {
		t.Fatalf("unexpected metrics: %+v", metrics)
	}

	// Webhook retry: first fails with 500, then succeeds on retry, then 409 on re-retry
	var failNext atomic.Bool
	failNext.Store(true)
	whSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failNext.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer whSrv.Close()

	ep, _ := store.CreateWebhookEndpoint(whSrv.URL, "secret_retry_test")
	_ = store.EnqueueDelivery(ep.ID, "webhook.test", nil, time.Now().Unix()-1, "evt_retry_1", nil)
	srv.webhooks.ProcessOnce(context.Background())

	dels, _ := store.ListDeliveries(5)
	if len(dels) == 0 || dels[0].Delivery.DeliveredAt != nil {
		t.Fatalf("expected failed undelivered row")
	}
	delID := dels[0].Delivery.ID

	failNext.Store(false)
	retryRR := doAdmin("POST", "/admin/api/deliveries/"+strings.TrimSpace(jsonNumber(delID))+"/retry", nil)
	if retryRR.Code != http.StatusOK {
		t.Fatalf("retry failed: %d %s", retryRR.Code, retryRR.Body.String())
	}
	// Wait briefly for async ProcessOnce goroutine to deliver
	for i := 0; i < 20; i++ {
		dels, _ = store.ListDeliveries(5)
		if dels[0].Delivery.DeliveredAt != nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if dels[0].Delivery.DeliveredAt == nil {
		t.Fatalf("expected delivery to succeed after retry")
	}

	// Retrying an already-delivered row must return 409
	retryAgain := doAdmin("POST", "/admin/api/deliveries/"+jsonNumber(delID)+"/retry", nil)
	if retryAgain.Code != http.StatusConflict {
		t.Fatalf("expected 409 on already-delivered retry, got %d", retryAgain.Code)
	}
}

func jsonNumber(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
