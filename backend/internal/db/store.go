package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrDuplicateID = errors.New("duplicate id")
)

// --- Settings ---------------------------------------------------------------

func (s *Store) GetSetting(key, def string) (string, error) {
	var val string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	return val, nil
}

func (s *Store) GetSettings() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// --- Invoices ---------------------------------------------------------------

func (s *Store) InsertInvoice(inv *Invoice) error {
	_, err := s.DB.Exec(`
		INSERT INTO invoices (
			id, created_at, created_height, expires_at, amount_atomic,
			memo, label, metadata, status, paid_atomic, confirmed_at,
			late_payment, overpaid
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.ID, inv.CreatedAt, inv.CreatedHeight, inv.ExpiresAt, inv.AmountAtomic,
		inv.Memo, inv.Label, inv.Metadata, inv.Status, inv.PaidAtomic, inv.ConfirmedAt,
		boolToInt(inv.LatePayment), boolToInt(inv.Overpaid),
	)
	if err != nil && isUniqueConstraintErr(err) {
		return ErrDuplicateID
	}
	return err
}

func (s *Store) GetInvoice(id string) (*Invoice, error) {
	row := s.DB.QueryRow(`
		SELECT id, created_at, created_height, expires_at, amount_atomic,
		       memo, label, metadata, status, paid_atomic, confirmed_at,
		       late_payment, overpaid
		FROM invoices WHERE id = ?`, id)
	inv, err := scanInvoice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return inv, err
}

func (s *Store) ListInvoices(status string, statuses []string, limit, offset int) ([]*Invoice, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var where []string
	var args []any
	if status != "" {
		where = append(where, "status = ?")
		args = append(args, status)
	}
	if len(statuses) > 0 {
		placeholders := make([]string, len(statuses))
		for i, st := range statuses {
			placeholders[i] = "?"
			args = append(args, st)
		}
		where = append(where, "status IN ("+strings.Join(placeholders, ",")+")")
	}

	q := `SELECT id, created_at, created_height, expires_at, amount_atomic,
	             memo, label, metadata, status, paid_atomic, confirmed_at,
	             late_payment, overpaid
	      FROM invoices`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)

	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Invoice
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) UpdateInvoice(id string, u InvoiceUpdate) error {
	var sets []string
	var args []any
	if u.Status != nil {
		sets = append(sets, "status = ?")
		args = append(args, *u.Status)
	}
	if u.PaidAtomic != nil {
		sets = append(sets, "paid_atomic = ?")
		args = append(args, *u.PaidAtomic)
	}
	if u.ConfirmedAt != nil {
		sets = append(sets, "confirmed_at = ?")
		args = append(args, *u.ConfirmedAt)
	}
	if u.LatePayment != nil {
		sets = append(sets, "late_payment = ?")
		args = append(args, boolToInt(*u.LatePayment))
	}
	if u.Overpaid != nil {
		sets = append(sets, "overpaid = ?")
		args = append(args, boolToInt(*u.Overpaid))
	}
	if u.Metadata != nil {
		sets = append(sets, "metadata = ?")
		args = append(args, *u.Metadata)
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, id)
	_, err := s.DB.Exec("UPDATE invoices SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	return err
}

func (s *Store) InvoiceStatusCounts() (map[string]int, error) {
	rows, err := s.DB.Query(`SELECT status, COUNT(*) FROM invoices GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{
		"pending":   0,
		"seen":      0,
		"confirmed": 0,
		"expired":   0,
		"cancelled": 0,
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		counts[st] = n
	}
	return counts, rows.Err()
}

// --- Payments ---------------------------------------------------------------

func (s *Store) InsertPayment(p *Payment) (bool, error) {
	res, err := s.DB.Exec(`
		INSERT OR IGNORE INTO payments (
			txid, output_index, invoice_id, amount_atomic, block_height,
			memo_hex, matched_at, match_method
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.TxID, p.OutputIndex, p.InvoiceID, p.AmountAtomic, p.BlockHeight,
		p.MemoHex, p.MatchedAt, p.MatchMethod,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) GetPaymentKeys() (map[PaymentKey]struct{}, error) {
	rows, err := s.DB.Query(`SELECT txid, output_index FROM payments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	keys := make(map[PaymentKey]struct{})
	for rows.Next() {
		var k PaymentKey
		if err := rows.Scan(&k.TxID, &k.OutputIndex); err != nil {
			return nil, err
		}
		keys[k] = struct{}{}
	}
	return keys, rows.Err()
}

func (s *Store) PaymentsForInvoice(invID string) ([]*Payment, error) {
	rows, err := s.DB.Query(`
		SELECT txid, output_index, invoice_id, amount_atomic, block_height,
		       memo_hex, matched_at, match_method
		FROM payments WHERE invoice_id = ?
		ORDER BY matched_at, txid`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) PaymentsForInvoices(invIDs []string) (map[string][]*Payment, error) {
	out := make(map[string][]*Payment, len(invIDs))
	for _, id := range invIDs {
		out[id] = nil
	}
	if len(invIDs) == 0 {
		return out, nil
	}

	placeholders := make([]string, len(invIDs))
	args := make([]any, len(invIDs))
	for i, id := range invIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	q := `SELECT txid, output_index, invoice_id, amount_atomic, block_height,
	             memo_hex, matched_at, match_method
	      FROM payments WHERE invoice_id IN (` + strings.Join(placeholders, ",") + `)
	      ORDER BY matched_at, txid`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out[p.InvoiceID] = append(out[p.InvoiceID], p)
	}
	return out, rows.Err()
}

// --- Webhook Endpoints ------------------------------------------------------

func (s *Store) CreateWebhookEndpoint(url, secret string) (*WebhookEndpoint, error) {
	now := time.Now().Unix()
	res, err := s.DB.Exec(`
		INSERT INTO webhook_endpoints (url, secret, active, created_at)
		VALUES (?, ?, 1, ?)`, url, secret, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &WebhookEndpoint{
		ID:        id,
		URL:       url,
		Secret:    secret,
		Active:    true,
		CreatedAt: now,
	}, nil
}

func (s *Store) GetWebhookEndpoint(id int64) (*WebhookEndpoint, error) {
	var ep WebhookEndpoint
	var active int
	err := s.DB.QueryRow(`
		SELECT id, url, secret, active, created_at
		FROM webhook_endpoints WHERE id = ?`, id,
	).Scan(&ep.ID, &ep.URL, &ep.Secret, &active, &ep.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ep.Active = active != 0
	return &ep, nil
}

func (s *Store) ListWebhookEndpoints(activeOnly bool) ([]*WebhookEndpoint, error) {
	q := `SELECT id, url, secret, active, created_at FROM webhook_endpoints`
	if activeOnly {
		q += ` WHERE active = 1`
	}
	q += ` ORDER BY id`
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*WebhookEndpoint
	for rows.Next() {
		var ep WebhookEndpoint
		var active int
		if err := rows.Scan(&ep.ID, &ep.URL, &ep.Secret, &active, &ep.CreatedAt); err != nil {
			return nil, err
		}
		ep.Active = active != 0
		out = append(out, &ep)
	}
	return out, rows.Err()
}

func (s *Store) SetWebhookEndpointActive(id int64, active bool) error {
	_, err := s.DB.Exec(`UPDATE webhook_endpoints SET active = ? WHERE id = ?`, boolToInt(active), id)
	return err
}

func (s *Store) DeleteWebhookEndpoint(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM webhook_deliveries WHERE endpoint_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM webhook_endpoints WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Webhook Deliveries -----------------------------------------------------

func (s *Store) EnqueueDelivery(endpointID int64, event string, invoiceID *string, nextAttemptAt int64, eventID string, previousStatus *string) error {
	_, err := s.DB.Exec(`
		INSERT INTO webhook_deliveries (
			endpoint_id, event, event_id, previous_status, invoice_id,
			next_attempt_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		endpointID, event, eventID, previousStatus, invoiceID, nextAttemptAt, time.Now().Unix(),
	)
	return err
}

func (s *Store) PendingDeliveries(now int64) ([]*DeliveryWithEndpoint, error) {
	rows, err := s.DB.Query(`
		SELECT d.id, d.endpoint_id, d.event, d.event_id, d.previous_status,
		       d.invoice_id, d.attempts, d.next_attempt_at, d.last_status,
		       d.last_error, d.delivered_at, d.created_at,
		       e.url, e.secret
		FROM webhook_deliveries d
		JOIN webhook_endpoints e ON e.id = d.endpoint_id
		WHERE d.delivered_at IS NULL AND d.next_attempt_at <= ?
		ORDER BY d.id
		LIMIT 20`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*DeliveryWithEndpoint
	for rows.Next() {
		var item DeliveryWithEndpoint
		var epURL, epSecret string
		if err := scanDelivery(rows, &item.Delivery, &epURL, &epSecret); err != nil {
			return nil, err
		}
		item.EndpointURL = &epURL
		item.EndpointSecret = &epSecret
		out = append(out, &item)
	}
	return out, rows.Err()
}

func (s *Store) UpdateDelivery(id int64, attempts int, lastStatus *int, lastError string, deliveredAt *int64, nextAttemptAt int64) error {
	_, err := s.DB.Exec(`
		UPDATE webhook_deliveries
		SET attempts = ?, last_status = ?, last_error = ?, delivered_at = ?, next_attempt_at = ?
		WHERE id = ?`,
		attempts, lastStatus, lastError, deliveredAt, nextAttemptAt, id,
	)
	return err
}

// RetryDelivery resets an undelivered webhook row so the dispatcher sends it
// immediately. Returns false if the delivery does not exist or was already delivered.
func (s *Store) RetryDelivery(id int64) (bool, error) {
	res, err := s.DB.Exec(`
		UPDATE webhook_deliveries
		SET attempts = 0, next_attempt_at = ?, last_error = NULL
		WHERE id = ? AND delivered_at IS NULL`,
		time.Now().Unix(), id,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

type DailyMetric struct {
	Date           string `json:"date"`
	VolumeAtomic   int64  `json:"volume_atomic"`
	ConfirmedCount int    `json:"confirmed_count"`
	CreatedCount   int    `json:"created_count"`
	PayoutsAtomic  int64  `json:"payouts_atomic"`
	PayoutsCount   int    `json:"payouts_count"`
}

type MetricsSummary struct {
	TotalVolumeAtomic   int64         `json:"total_volume_atomic"`
	Volume24hAtomic     int64         `json:"volume_24h_atomic"`
	TotalPayoutsAtomic  int64         `json:"total_payouts_atomic"`
	ConfirmedCount      int           `json:"confirmed_count"`
	ExpiredCount        int           `json:"expired_count"`
	DeliveriesTotal     int           `json:"deliveries_total"`
	DeliveriesSucceeded int           `json:"deliveries_succeeded"`
	Series              []DailyMetric `json:"series"`
}

func (s *Store) GetMetrics(days int) (*MetricsSummary, error) {
	if days < 1 {
		days = 14
	}
	if days > 90 {
		days = 90
	}
	now := time.Now().UTC()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	windowStart := todayStart.AddDate(0, 0, -(days - 1))

	m := &MetricsSummary{}
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(paid_atomic), 0), COUNT(*) FROM invoices WHERE status = 'confirmed'`).
		Scan(&m.TotalVolumeAtomic, &m.ConfirmedCount)
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(paid_atomic), 0) FROM invoices WHERE status = 'confirmed' AND COALESCE(confirmed_at, created_at) >= ?`,
		now.Unix()-86400).Scan(&m.Volume24hAtomic)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM invoices WHERE status = 'expired'`).
		Scan(&m.ExpiredCount)
	_ = s.DB.QueryRow(`SELECT COALESCE(SUM(amount_atomic), 0) FROM payouts WHERE txid IS NOT NULL`).
		Scan(&m.TotalPayoutsAtomic)
	_ = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN delivered_at IS NOT NULL THEN 1 ELSE 0 END), 0) FROM webhook_deliveries`).
		Scan(&m.DeliveriesTotal, &m.DeliveriesSucceeded)

	byDate := make(map[string]*DailyMetric, days)
	series := make([]DailyMetric, days)
	for i := 0; i < days; i++ {
		d := windowStart.AddDate(0, 0, i).Format("2006-01-02")
		series[i] = DailyMetric{Date: d}
		byDate[d] = &series[i]
	}

	startUnix := windowStart.Unix()
	if rows, err := s.DB.Query(`
		SELECT date(created_at, 'unixepoch') AS d, COUNT(*)
		FROM invoices WHERE created_at >= ?
		GROUP BY d`, startUnix); err == nil {
		for rows.Next() {
			var d string
			var n int
			if rows.Scan(&d, &n) == nil {
				if cell, ok := byDate[d]; ok {
					cell.CreatedCount = n
				}
			}
		}
		rows.Close()
	}

	if rows, err := s.DB.Query(`
		SELECT date(COALESCE(confirmed_at, created_at), 'unixepoch') AS d, COUNT(*), COALESCE(SUM(paid_atomic), 0)
		FROM invoices WHERE status = 'confirmed' AND COALESCE(confirmed_at, created_at) >= ?
		GROUP BY d`, startUnix); err == nil {
		for rows.Next() {
			var d string
			var n int
			var vol int64
			if rows.Scan(&d, &n, &vol) == nil {
				if cell, ok := byDate[d]; ok {
					cell.ConfirmedCount = n
					cell.VolumeAtomic = vol
				}
			}
		}
		rows.Close()
	}

	if rows, err := s.DB.Query(`
		SELECT date(created_at, 'unixepoch') AS d, COUNT(*), COALESCE(SUM(amount_atomic), 0)
		FROM payouts WHERE txid IS NOT NULL AND created_at >= ?
		GROUP BY d`, startUnix); err == nil {
		for rows.Next() {
			var d string
			var n int
			var vol int64
			if rows.Scan(&d, &n, &vol) == nil {
				if cell, ok := byDate[d]; ok {
					cell.PayoutsCount = n
					cell.PayoutsAtomic = vol
				}
			}
		}
		rows.Close()
	}

	m.Series = series
	return m, nil
}

func (s *Store) ListDeliveries(limit int) ([]*DeliveryWithEndpoint, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.DB.Query(`
		SELECT d.id, d.endpoint_id, d.event, d.event_id, d.previous_status,
		       d.invoice_id, d.attempts, d.next_attempt_at, d.last_status,
		       d.last_error, d.delivered_at, d.created_at,
		       e.url
		FROM webhook_deliveries d
		LEFT JOIN webhook_endpoints e ON e.id = d.endpoint_id
		ORDER BY d.id DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*DeliveryWithEndpoint
	for rows.Next() {
		var item DeliveryWithEndpoint
		var epURL sql.NullString
		d := &item.Delivery
		if err := rows.Scan(
			&d.ID, &d.EndpointID, &d.Event, &d.EventID, &d.PreviousStatus,
			&d.InvoiceID, &d.Attempts, &d.NextAttemptAt, &d.LastStatus,
			&d.LastError, &d.DeliveredAt, &d.CreatedAt, &epURL,
		); err != nil {
			return nil, err
		}
		if epURL.Valid {
			u := epURL.String
			item.EndpointURL = &u
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}

func (s *Store) DeliveriesForInvoice(invID string) ([]*WebhookDelivery, error) {
	rows, err := s.DB.Query(`
		SELECT id, endpoint_id, event, event_id, previous_status,
		       invoice_id, attempts, next_attempt_at, last_status,
		       last_error, delivered_at, created_at
		FROM webhook_deliveries
		WHERE invoice_id = ?
		ORDER BY id`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*WebhookDelivery
	for rows.Next() {
		var d WebhookDelivery
		if err := rows.Scan(
			&d.ID, &d.EndpointID, &d.Event, &d.EventID, &d.PreviousStatus,
			&d.InvoiceID, &d.Attempts, &d.NextAttemptAt, &d.LastStatus,
			&d.LastError, &d.DeliveredAt, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, &d)
	}
	return out, rows.Err()
}

// --- Payouts ----------------------------------------------------------------

// ReservePayout atomically reserves an idempotency_key for a new payout.
// Returns (existing, false, nil) if the key already exists (caller checks
// existing.TxID to distinguish completed replay vs in-flight/failed), or
// (created, true, nil) if this caller won the reservation and may send.
func (s *Store) ReservePayout(p *Payout) (*Payout, bool, error) {
	pending := "pending"
	res, err := s.DB.Exec(`
		INSERT OR IGNORE INTO payouts (
			created_at, address, amount_atomic, memo, txid, fee_atomic, idempotency_key, error
		) VALUES (?, ?, ?, ?, NULL, NULL, ?, ?)`,
		p.CreatedAt, p.Address, p.AmountAtomic, p.Memo, p.IdempotencyKey, pending,
	)
	if err != nil {
		return nil, false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		id, _ := res.LastInsertId()
		p.ID = id
		p.Error = &pending
		return p, true, nil
	}
	existing, err := s.GetPayoutByKey(p.IdempotencyKey)
	if err != nil {
		return nil, false, err
	}
	return existing, false, nil
}

// ReclaimFailedPayout lets a caller retry a previously failed payout with the
// same idempotency_key if and only if txid IS NULL and error != 'pending'.
func (s *Store) ReclaimFailedPayout(key, address string, amountAtomic int64, memo *string) (bool, error) {
	res, err := s.DB.Exec(`
		UPDATE payouts
		SET address = ?, amount_atomic = ?, memo = ?, error = 'pending'
		WHERE idempotency_key = ? AND txid IS NULL AND (error IS NULL OR error != 'pending')`,
		address, amountAtomic, memo, key,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) InsertPayout(p *Payout) error {
	res, err := s.DB.Exec(`
		INSERT OR IGNORE INTO payouts (
			created_at, address, amount_atomic, memo, txid, fee_atomic, idempotency_key, error
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.CreatedAt, p.Address, p.AmountAtomic, p.Memo, p.TxID, p.FeeAtomic, p.IdempotencyKey, p.Error,
	)
	if err != nil {
		return err
	}
	if id, err := res.LastInsertId(); err == nil {
		p.ID = id
	}
	return nil
}

func (s *Store) UpdatePayoutSent(key string, txid *string, feeAtomic *int64) error {
	_, err := s.DB.Exec(`
		UPDATE payouts SET txid = ?, fee_atomic = ?, error = NULL
		WHERE idempotency_key = ?`, txid, feeAtomic, key)
	return err
}

func (s *Store) UpdatePayoutError(key, errMsg string) error {
	_, err := s.DB.Exec(`UPDATE payouts SET error = ? WHERE idempotency_key = ?`, errMsg, key)
	return err
}

func (s *Store) GetPayoutByKey(key string) (*Payout, error) {
	row := s.DB.QueryRow(`
		SELECT id, created_at, address, amount_atomic, memo, txid, fee_atomic, idempotency_key, error
		FROM payouts WHERE idempotency_key = ?`, key)
	p, err := scanPayout(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) GetPayout(id int64) (*Payout, error) {
	row := s.DB.QueryRow(`
		SELECT id, created_at, address, amount_atomic, memo, txid, fee_atomic, idempotency_key, error
		FROM payouts WHERE id = ?`, id)
	p, err := scanPayout(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *Store) ListPayouts(limit int) ([]*Payout, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.DB.Query(`
		SELECT id, created_at, address, amount_atomic, memo, txid, fee_atomic, idempotency_key, error
		FROM payouts ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Payout
	for rows.Next() {
		p, err := scanPayout(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- API Keys ---------------------------------------------------------------

func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAPIKey(kind, name, rawKey string) (*APIKey, error) {
	hash := HashAPIKey(rawKey)
	prefix := rawKey
	if len(prefix) > 6 {
		prefix = rawKey[:6]
	}
	now := time.Now().Unix()
	if _, err := s.DB.Exec(`
		INSERT OR IGNORE INTO api_keys (kind, name, key_hash, prefix, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		kind, name, hash, prefix, now,
	); err != nil {
		return nil, err
	}
	return s.getAPIKeyByHash(hash)
}

func (s *Store) getAPIKeyByHash(hash string) (*APIKey, error) {
	var k APIKey
	err := s.DB.QueryRow(`
		SELECT id, kind, name, key_hash, prefix, created_at, last_used_at, revoked_at
		FROM api_keys WHERE key_hash = ?`, hash,
	).Scan(&k.ID, &k.Kind, &k.Name, &k.KeyHash, &k.Prefix, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

func (s *Store) VerifyAPIKey(kind, rawKey string) (*APIKey, error) {
	hash := HashAPIKey(rawKey)
	var k APIKey
	err := s.DB.QueryRow(`
		SELECT id, kind, name, key_hash, prefix, created_at, last_used_at, revoked_at
		FROM api_keys
		WHERE kind = ? AND key_hash = ? AND revoked_at IS NULL`,
		kind, hash,
	).Scan(&k.ID, &k.Kind, &k.Name, &k.KeyHash, &k.Prefix, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	_, _ = s.DB.Exec(`UPDATE api_keys SET last_used_at = ? WHERE id = ?`, now, k.ID)
	k.LastUsedAt = &now
	return &k, nil
}

func (s *Store) ListAPIKeys() ([]*APIKey, error) {
	rows, err := s.DB.Query(`
		SELECT id, kind, name, key_hash, prefix, created_at, last_used_at, revoked_at
		FROM api_keys ORDER BY kind, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Kind, &k.Name, &k.KeyHash, &k.Prefix, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, &k)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIKey(id int64) (bool, error) {
	res, err := s.DB.Exec(`
		UPDATE api_keys SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		time.Now().Unix(), id,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) HasActiveAPIKeys(kind string) (bool, error) {
	var one int
	err := s.DB.QueryRow(`SELECT 1 FROM api_keys WHERE kind = ? AND revoked_at IS NULL LIMIT 1`, kind).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// --- Wallet Sign-in Challenges & Lockout ------------------------------------

func (s *Store) CreateAuthChallenge(nonce string, now int64) error {
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO auth_challenges (nonce, created_at) VALUES (?, ?)`, nonce, now)
	return err
}

func (s *Store) GetAuthChallenge(nonce string) (*AuthChallenge, error) {
	var c AuthChallenge
	err := s.DB.QueryRow(`SELECT nonce, created_at, used_at FROM auth_challenges WHERE nonce = ?`, nonce).
		Scan(&c.Nonce, &c.CreatedAt, &c.UsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) ConsumeAuthChallenge(nonce string, now int64) (bool, error) {
	res, err := s.DB.Exec(`UPDATE auth_challenges SET used_at = ? WHERE nonce = ? AND used_at IS NULL`, now, nonce)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) RecordAuthFailure(ip string, now int64) error {
	_, err := s.DB.Exec(`INSERT INTO auth_attempts (ip, created_at) VALUES (?, ?)`, ip, now)
	return err
}

func (s *Store) CountRecentAuthFailures(ip string, windowStart int64) (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM auth_attempts WHERE ip = ? AND created_at >= ?`, ip, windowStart).Scan(&n)
	return n, err
}

func (s *Store) ClearAuthFailures(ip string) error {
	_, err := s.DB.Exec(`DELETE FROM auth_attempts WHERE ip = ?`, ip)
	return err
}

func (s *Store) SweepAuthChallenges(now, challengeTTL, lockoutWindow int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM auth_challenges WHERE used_at IS NOT NULL OR created_at < ?`, now-challengeTTL); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM auth_attempts WHERE created_at < ?`, now-lockoutWindow); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Payment Links ----------------------------------------------------------

func (s *Store) CreatePaymentLink(pl *PaymentLink) (*PaymentLink, error) {
	now := time.Now().Unix()
	res, err := s.DB.Exec(`
		INSERT INTO payment_links (slug, title, description, amount_atomic, expiry_minutes, active, created_at)
		VALUES (?, ?, ?, ?, ?, 1, ?)`,
		pl.Slug, pl.Title, pl.Description, pl.AmountAtomic, pl.ExpiryMinutes, now,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrDuplicateID
		}
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	cp := *pl
	cp.ID = id
	cp.Active = true
	cp.CreatedAt = now
	return &cp, nil
}

func (s *Store) GetPaymentLinkBySlug(slug string) (*PaymentLink, error) {
	var pl PaymentLink
	var active int
	err := s.DB.QueryRow(`
		SELECT id, slug, title, description, amount_atomic, expiry_minutes, active, created_at
		FROM payment_links WHERE slug = ?`, slug,
	).Scan(&pl.ID, &pl.Slug, &pl.Title, &pl.Description, &pl.AmountAtomic, &pl.ExpiryMinutes, &active, &pl.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pl.Active = active != 0
	return &pl, nil
}

func (s *Store) GetPaymentLink(id int64) (*PaymentLink, error) {
	var pl PaymentLink
	var active int
	err := s.DB.QueryRow(`
		SELECT id, slug, title, description, amount_atomic, expiry_minutes, active, created_at
		FROM payment_links WHERE id = ?`, id,
	).Scan(&pl.ID, &pl.Slug, &pl.Title, &pl.Description, &pl.AmountAtomic, &pl.ExpiryMinutes, &active, &pl.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pl.Active = active != 0
	return &pl, nil
}

func (s *Store) ListPaymentLinks() ([]*PaymentLink, error) {
	rows, err := s.DB.Query(`
		SELECT id, slug, title, description, amount_atomic, expiry_minutes, active, created_at
		FROM payment_links ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*PaymentLink
	for rows.Next() {
		var pl PaymentLink
		var active int
		if err := rows.Scan(&pl.ID, &pl.Slug, &pl.Title, &pl.Description, &pl.AmountAtomic, &pl.ExpiryMinutes, &active, &pl.CreatedAt); err != nil {
			return nil, err
		}
		pl.Active = active != 0
		out = append(out, &pl)
	}
	return out, rows.Err()
}

func (s *Store) SetPaymentLinkActive(id int64, active bool) error {
	_, err := s.DB.Exec(`UPDATE payment_links SET active = ? WHERE id = ?`, boolToInt(active), id)
	return err
}

func (s *Store) DeletePaymentLink(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM payment_links WHERE id = ?`, id)
	return err
}

// --- Helpers ----------------------------------------------------------------

type rowScanner interface {
	Scan(dest ...any) error
}

func scanInvoice(r rowScanner) (*Invoice, error) {
	var inv Invoice
	var late, over int
	err := r.Scan(
		&inv.ID, &inv.CreatedAt, &inv.CreatedHeight, &inv.ExpiresAt, &inv.AmountAtomic,
		&inv.Memo, &inv.Label, &inv.Metadata, &inv.Status, &inv.PaidAtomic, &inv.ConfirmedAt,
		&late, &over,
	)
	if err != nil {
		return nil, err
	}
	inv.LatePayment = late != 0
	inv.Overpaid = over != 0
	return &inv, nil
}

func scanPayment(r rowScanner) (*Payment, error) {
	var p Payment
	err := r.Scan(
		&p.TxID, &p.OutputIndex, &p.InvoiceID, &p.AmountAtomic, &p.BlockHeight,
		&p.MemoHex, &p.MatchedAt, &p.MatchMethod,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func scanPayout(r rowScanner) (*Payout, error) {
	var p Payout
	err := r.Scan(
		&p.ID, &p.CreatedAt, &p.Address, &p.AmountAtomic, &p.Memo,
		&p.TxID, &p.FeeAtomic, &p.IdempotencyKey, &p.Error,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func scanDelivery(r rowScanner, d *WebhookDelivery, epURL, epSecret *string) error {
	return r.Scan(
		&d.ID, &d.EndpointID, &d.Event, &d.EventID, &d.PreviousStatus,
		&d.InvoiceID, &d.Attempts, &d.NextAttemptAt, &d.LastStatus,
		&d.LastError, &d.DeliveredAt, &d.CreatedAt,
		epURL, epSecret,
	)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "PRIMARY KEY")
}

// SeedAPIKeys imports config-borne credentials once into api_keys so they can
// be managed and revoked from the admin panel.
func (s *Store) SeedAPIKeys(apiToken, payoutKey string, force bool) error {
	if !force {
		seeded, err := s.GetSetting("api_keys_seeded", "")
		if err != nil {
			return err
		}
		if seeded == "1" {
			return nil
		}
	}
	if apiToken != "" && !strings.HasPrefix(apiToken, "CHANGE_ME") {
		if _, err := s.CreateAPIKey("merchant", "config (seeded)", apiToken); err != nil {
			return fmt.Errorf("seed merchant key: %w", err)
		}
	}
	if payoutKey != "" {
		if _, err := s.CreateAPIKey("payouts", "config (seeded)", payoutKey); err != nil {
			return fmt.Errorf("seed payouts key: %w", err)
		}
	}
	return s.SetSetting("api_keys_seeded", "1")
}
