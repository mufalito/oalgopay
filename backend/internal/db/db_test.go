package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAndLegacySchemaCompatibility(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "legacy_gateway.db")

	// Simulate an older Python gateway.db missing created_height & event_id columns.
	rawDB, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	_, err = rawDB.Exec(`
		CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
		CREATE TABLE invoices (
			id TEXT PRIMARY KEY,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			amount_atomic INTEGER NOT NULL,
			memo TEXT NOT NULL,
			label TEXT,
			metadata TEXT NOT NULL DEFAULT '{}',
			status TEXT NOT NULL,
			paid_atomic INTEGER NOT NULL DEFAULT 0,
			confirmed_at INTEGER,
			late_payment INTEGER NOT NULL DEFAULT 0,
			overpaid INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE webhook_endpoints (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL,
			secret TEXT NOT NULL,
			active INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE webhook_deliveries (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			endpoint_id INTEGER NOT NULL REFERENCES webhook_endpoints(id),
			event TEXT NOT NULL,
			invoice_id TEXT,
			attempts INTEGER NOT NULL DEFAULT 0,
			next_attempt_at INTEGER NOT NULL,
			last_status INTEGER,
			last_error TEXT,
			delivered_at INTEGER,
			created_at INTEGER NOT NULL
		);
		INSERT INTO invoices (id, created_at, expires_at, amount_atomic, memo, status)
		VALUES ('INV-LEGACY23', 1000, 4600, 100000000, 'INV-LEGACY23', 'pending');
	`)
	rawDB.Close()
	if err != nil {
		t.Fatalf("seed legacy db: %v", err)
	}

	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(legacy db) failed: %v", err)
	}
	defer store.Close()

	inv, err := store.GetInvoice("INV-LEGACY23")
	if err != nil || inv == nil {
		t.Fatalf("expected legacy invoice, got inv=%v err=%v", inv, err)
	}
	if inv.CreatedHeight != 0 {
		t.Fatalf("expected default created_height=0, got %d", inv.CreatedHeight)
	}
}

func TestReservePayoutIdempotency(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open(:memory:) failed: %v", err)
	}
	defer store.Close()

	p := &Payout{
		CreatedAt:      time.Now().Unix(),
		Address:        "ADDRESS_TEST_1234",
		AmountAtomic:   100_000_000,
		IdempotencyKey: "payout:abc12345:20261202",
	}
	_, won1, err := store.ReservePayout(p)
	if err != nil || !won1 {
		t.Fatalf("first reserve should win: won=%v err=%v", won1, err)
	}

	existing, won2, err := store.ReservePayout(p)
	if err != nil || won2 || existing == nil {
		t.Fatalf("second reserve should lose and return existing: won=%v existing=%v err=%v", won2, existing, err)
	}

	// While error == 'pending', reclaim must fail.
	ok, err := store.ReclaimFailedPayout(p.IdempotencyKey, p.Address, p.AmountAtomic, nil)
	if err != nil || ok {
		t.Fatalf("reclaim should fail while pending: ok=%v err=%v", ok, err)
	}

	// Once marked failed, reclaim succeeds.
	if err := store.UpdatePayoutError(p.IdempotencyKey, "node offline"); err != nil {
		t.Fatalf("UpdatePayoutError: %v", err)
	}
	ok, err = store.ReclaimFailedPayout(p.IdempotencyKey, p.Address, p.AmountAtomic, nil)
	if err != nil || !ok {
		t.Fatalf("reclaim should succeed after error: ok=%v err=%v", ok, err)
	}
}

func TestAPIKeyKindIsolationAndRevocation(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	rec, err := store.CreateAPIKey("payouts", "worker", "payouts_secret_1234567890")
	if err != nil || rec == nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if k, _ := store.VerifyAPIKey("merchant", "payouts_secret_1234567890"); k != nil {
		t.Fatalf("payouts key must not authenticate merchant scope")
	}
	if k, _ := store.VerifyAPIKey("payouts", "payouts_secret_1234567890"); k == nil {
		t.Fatalf("payouts key should authenticate payouts scope")
	}
	revoked, err := store.RevokeAPIKey(rec.ID)
	if err != nil || !revoked {
		t.Fatalf("RevokeAPIKey: revoked=%v err=%v", revoked, err)
	}
	if k, _ := store.VerifyAPIKey("payouts", "payouts_secret_1234567890"); k != nil {
		t.Fatalf("revoked key must be rejected")
	}
}
