// Zero-dependency Go stdlib integration example:
//   - Create an invoice via POST /api/v1/invoices
//   - Send an idempotent payout via POST /api/v1/payouts
//   - Receive and verify HMAC-SHA256 webhooks on :4001/webhooks/oalgopay
//
// Run:
//   OALGOPAY_URL=http://127.0.0.1:8096 \
//   OALGOPAY_MERCHANT_KEY=merchant_... \
//   OALGOPAY_WEBHOOK_SECRET=... \
//   go run main.go
package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type WebhookPayload struct {
	EventID        string  `json:"event_id"`
	Event          string  `json:"event"`
	EventCreatedAt int64   `json:"event_created_at"`
	PreviousStatus *string `json:"previous_status"`
	Invoice        *struct {
		ID       string         `json:"id"`
		Status   string         `json:"status"`
		PaidBNT  string         `json:"paid_bnt"`
		Metadata map[string]any `json:"metadata"`
	} `json:"invoice"`
}

func verifySignature(secret, header string, rawBody []byte) bool {
	var tsStr, v1 string
	for _, part := range strings.Split(header, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		if kv[0] == "t" {
			tsStr = kv[1]
		} else if kv[0] == "v1" {
			v1 = kv[1]
		}
	}
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil || v1 == "" {
		return false
	}
	if math.Abs(float64(time.Now().Unix()-ts)) > 300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tsStr + "."))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(v1), []byte(expected))
}

func createInvoice(gateway, merchantKey, amountBNT, label string, meta map[string]any) (map[string]any, error) {
	body, _ := json.Marshal(map[string]any{
		"amount_bnt": amountBNT,
		"label":      label,
		"metadata":   meta,
	})
	req, _ := http.NewRequest(http.MethodPost, gateway+"/api/v1/invoices", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+merchantKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out map[string]any
	return out, json.Unmarshal(raw, &out)
}

func main() {
	gateway := strings.TrimRight(os.Getenv("OALGOPAY_URL"), "/")
	if gateway == "" {
		gateway = "http://127.0.0.1:8096"
	}
	merchantKey := os.Getenv("OALGOPAY_MERCHANT_KEY")
	webhookSecret := os.Getenv("OALGOPAY_WEBHOOK_SECRET")

	if merchantKey != "" {
		inv, err := createInvoice(gateway, merchantKey, "1.5", "Go SDK Order #42", map[string]any{"order_id": 42})
		if err != nil {
			log.Printf("create invoice failed: %v", err)
		} else {
			log.Printf("created invoice %s -> %s", inv["id"], inv["pay_url"])
		}
	}

	var mu sync.Mutex
	seen := make(map[string]bool)

	http.HandleFunc("POST /webhooks/oalgopay", func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		if !verifySignature(webhookSecret, r.Header.Get("X-OalgoPay-Signature"), raw) {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}

		var ev WebhookPayload
		if err := json.Unmarshal(raw, &ev); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		mu.Lock()
		dup := seen[ev.EventID]
		seen[ev.EventID] = true
		mu.Unlock()
		if dup {
			w.WriteHeader(http.StatusOK)
			return
		}

		log.Printf("[webhook] %s event_id=%s", ev.Event, ev.EventID)
		if ev.Event == "invoice.confirmed" && ev.Invoice != nil {
			log.Printf("  -> confirmed %s (%s BNT), metadata=%v", ev.Invoice.ID, ev.Invoice.PaidBNT, ev.Invoice.Metadata)
		}
		w.WriteHeader(http.StatusOK)
	})

	log.Println("Webhook receiver listening on http://127.0.0.1:4001/webhooks/oalgopay")
	log.Fatal(http.ListenAndServe(":4001", nil))
}
