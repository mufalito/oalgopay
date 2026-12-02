package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mufalito/oalgopay/internal/db"
)

func TestWebhookSignatureAndDelivery(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	secret := "test_webhook_secret_abcdef"
	var gotBody []byte
	var gotSig, gotEvent, gotEventID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-OalgoPay-Signature")
		gotEvent = r.Header.Get("X-OalgoPay-Event")
		gotEventID = r.Header.Get("X-OalgoPay-Event-Id")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if _, err := store.CreateWebhookEndpoint(srv.URL, secret); err != nil {
		t.Fatalf("CreateWebhookEndpoint: %v", err)
	}

	d := NewDispatcher(store, func() string { return "https://pay.example.com" }, func() int64 { return 100 }, nil)
	d.EnqueueEvent("webhook.test", nil, nil)

	n := d.ProcessOnce(context.Background())
	if n != 1 {
		t.Fatalf("expected 1 delivery processed, got %d", n)
	}
	if gotEvent != "webhook.test" || !strings.HasPrefix(gotEventID, "evt_") {
		t.Fatalf("unexpected headers event=%q event_id=%q", gotEvent, gotEventID)
	}

	// Verify HMAC-SHA256 signature contract: t=<unix>,v1=<hex>
	parts := strings.Split(gotSig, ",")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "t=") || !strings.HasPrefix(parts[1], "v1=") {
		t.Fatalf("malformed signature header: %q", gotSig)
	}
	ts := strings.TrimPrefix(parts[0], "t=")
	v1 := strings.TrimPrefix(parts[1], "v1=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(gotBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	if v1 != expected {
		t.Fatalf("signature mismatch: got %s want %s", v1, expected)
	}
}
