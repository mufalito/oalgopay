package db

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DefaultSettings mirrors the Python gateway's initial settings table.
var DefaultSettings = map[string]string{
	"confirmations_required":   "10",
	"expiry_minutes":           "60",
	"amount_fallback_matching": "0",
	"display_handle":           "",
	"last_known_address":       "",
}

type Store struct {
	DB *sql.DB
}

// Open opens (or creates) a SQLite database at path, applies WAL/FK pragmas,
// runs idempotent schema migrations, and seeds default settings.
func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, fmt.Errorf("create db directory: %w", err)
			}
		}
	}

	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(30000)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)", path)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single open connection avoids SQLITE_BUSY under concurrent background workers.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	s := &Store{DB: conn}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func (s *Store) migrate() error {
	raw, err := migrationsFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		return err
	}
	if _, err := s.DB.Exec(string(raw)); err != nil {
		return err
	}

	// Idempotent column guards for pre-Alembic legacy gateway.db files.
	legacyCols := []struct {
		table string
		col   string
		ddl   string
	}{
		{"invoices", "created_height", "ALTER TABLE invoices ADD COLUMN created_height INTEGER NOT NULL DEFAULT 0"},
		{"webhook_deliveries", "event_id", "ALTER TABLE webhook_deliveries ADD COLUMN event_id TEXT"},
		{"webhook_deliveries", "previous_status", "ALTER TABLE webhook_deliveries ADD COLUMN previous_status TEXT"},
	}
	for _, c := range legacyCols {
		var count int
		q := fmt.Sprintf("SELECT COUNT(1) FROM pragma_table_info('%s') WHERE name = ?", c.table)
		if err := s.DB.QueryRow(q, c.col).Scan(&count); err != nil {
			return fmt.Errorf("check column %s.%s: %w", c.table, c.col, err)
		}
		if count == 0 {
			if _, err := s.DB.Exec(c.ddl); err != nil {
				return fmt.Errorf("add column %s.%s: %w", c.table, c.col, err)
			}
		}
	}

	for k, v := range DefaultSettings {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`, k, v); err != nil {
			return fmt.Errorf("seed setting %s: %w", k, err)
		}
	}
	return nil
}
