package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
)

var RetryBackoff = []int64{30, 120, 600, 1800, 7200} // 30s, 2m, 10m, 30m, 2h

const (
	MaxAttempts    = 5
	WorkerInterval = 5 * time.Second
	PermanentFail  = int64(2147483647) // 2^31 - 1, matches Python
)

type Envelope struct {
	EventID        string                `json:"event_id"`
	Event          string                `json:"event"`
	EventCreatedAt int64                 `json:"event_created_at"`
	PreviousStatus *string               `json:"previous_status"`
	Invoice        *invoices.InvoiceJSON `json:"invoice"`
}

// SignPayload produces the exact X-OalgoPay-Signature header:
// t=<unix>,v1=<hex(HMAC-SHA256(secret, "<t>." + rawBody))>
func SignPayload(secret string, timestamp int64, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", timestamp)))
	mac.Write(rawBody)
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

type Dispatcher struct {
	store         *db.Store
	httpClient    *http.Client
	publicBaseURL func() string
	chainHeight   func() int64
	logger        *slog.Logger
}

func NewDispatcher(store *db.Store, publicBaseURL func() string, chainHeight func() int64, logger *slog.Logger) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	return &Dispatcher{
		store:         store,
		httpClient:    &http.Client{Timeout: 10 * time.Second},
		publicBaseURL: publicBaseURL,
		chainHeight:   chainHeight,
		logger:        logger,
	}
}

// EnqueueEvent fans an event out to every active webhook endpoint.
func (d *Dispatcher) EnqueueEvent(event string, invoiceID *string, previousStatus *string) {
	endpoints, err := d.store.ListWebhookEndpoints(true)
	if err != nil {
		d.logger.Error("list webhook endpoints failed", "err", err)
		return
	}
	if len(endpoints) == 0 {
		return
	}
	now := time.Now().Unix()
	eventID := mintEventID()
	for _, ep := range endpoints {
		if err := d.store.EnqueueDelivery(ep.ID, event, invoiceID, now, eventID, previousStatus); err != nil {
			d.logger.Error("enqueue delivery failed", "endpoint_id", ep.ID, "err", err)
		}
	}
}

func mintEventID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return "evt_" + hex.EncodeToString(buf)
}

func (d *Dispatcher) buildPayload(del *db.WebhookDelivery) Envelope {
	eventID := ""
	if del.EventID != nil {
		eventID = *del.EventID
	}
	env := Envelope{
		EventID:        eventID,
		Event:          del.Event,
		EventCreatedAt: del.CreatedAt,
		PreviousStatus: del.PreviousStatus,
	}
	if del.InvoiceID != nil && *del.InvoiceID != "" {
		inv, err := d.store.GetInvoice(*del.InvoiceID)
		if err == nil && inv != nil {
			payments, _ := d.store.PaymentsForInvoice(inv.ID)
			settings, _ := d.store.GetSettings()
			addr, _ := d.store.GetSetting("last_known_address", "")
			baseURL := ""
			if d.publicBaseURL != nil {
				baseURL = d.publicBaseURL()
			}
			var height int64
			if d.chainHeight != nil {
				height = d.chainHeight()
			}
			ij := invoices.ToJSON(inv, payments, settings, baseURL, addr, height)
			env.Invoice = &ij
		}
	}
	return env
}

// ProcessOnce delivers all due pending webhook rows. Returns number processed.
func (d *Dispatcher) ProcessOnce(ctx context.Context) int {
	now := time.Now().Unix()
	due, err := d.store.PendingDeliveries(now)
	if err != nil {
		d.logger.Error("fetch pending deliveries failed", "err", err)
		return 0
	}

	sent := 0
	for _, row := range due {
		if ctx.Err() != nil {
			break
		}
		if row.EndpointURL == nil || row.EndpointSecret == nil {
			continue
		}
		del := &row.Delivery
		payload := d.buildPayload(del)
		raw, err := json.Marshal(payload)
		if err != nil {
			d.logger.Error("marshal webhook payload failed", "delivery_id", del.ID, "err", err)
			continue
		}

		ts := time.Now().Unix()
		sig := SignPayload(*row.EndpointSecret, ts, raw)

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, *row.EndpointURL, bytes.NewReader(raw))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "OalgoPay/1.0")
		req.Header.Set("X-OalgoPay-Event", del.Event)
		if del.EventID != nil {
			req.Header.Set("X-OalgoPay-Event-Id", *del.EventID)
		} else {
			req.Header.Set("X-OalgoPay-Event-Id", "")
		}
		if del.InvoiceID != nil {
			req.Header.Set("X-OalgoPay-Invoice", *del.InvoiceID)
		} else {
			req.Header.Set("X-OalgoPay-Invoice", "")
		}
		req.Header.Set("X-OalgoPay-Signature", sig)

		attempts := del.Attempts + 1
		var statusPtr *int
		var errMsg string

		resp, reqErr := d.httpClient.Do(req)
		if reqErr != nil {
			errMsg = reqErr.Error()
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			st := resp.StatusCode
			statusPtr = &st
		}

		if statusPtr != nil && *statusPtr >= 200 && *statusPtr < 300 {
			deliveredAt := time.Now().Unix()
			_ = d.store.UpdateDelivery(del.ID, attempts, statusPtr, "", &deliveredAt, deliveredAt)
			d.logger.Info("webhook delivered", "id", del.ID, "event", del.Event, "url", *row.EndpointURL, "status", *statusPtr)
		} else if attempts >= MaxAttempts {
			if errMsg == "" && statusPtr != nil {
				errMsg = fmt.Sprintf("HTTP %d", *statusPtr)
			}
			_ = d.store.UpdateDelivery(del.ID, attempts, statusPtr, errMsg, nil, PermanentFail)
			d.logger.Warn("webhook permanently failed", "id", del.ID, "attempts", attempts, "err", errMsg)
		} else {
			if errMsg == "" && statusPtr != nil {
				errMsg = fmt.Sprintf("HTTP %d", *statusPtr)
			}
			idx := attempts - 1
			if idx < 0 {
				idx = 0
			}
			if idx >= len(RetryBackoff) {
				idx = len(RetryBackoff) - 1
			}
			nextAt := now + RetryBackoff[idx]
			_ = d.store.UpdateDelivery(del.ID, attempts, statusPtr, errMsg, nil, nextAt)
		}
		sent++
	}
	return sent
}

// Run loops forever until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context) {
	d.logger.Info("webhook worker started")
	ticker := time.NewTicker(WorkerInterval)
	defer ticker.Stop()

	for {
		d.ProcessOnce(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
