package blocknet

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestClientCookieRotationOn401(t *testing.T) {
	tmp := t.TempDir()
	cookiePath := filepath.Join(tmp, "api.cookie")
	_ = os.WriteFile(cookiePath, []byte("old-cookie\n"), 0o600)

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") == "Bearer old-cookie" {
			// Simulate daemon restart regenerating api.cookie before returning 401
			_ = os.WriteFile(cookiePath, []byte("new-cookie\n"), 0o600)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Authorization") != "Bearer new-cookie" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"chain_height":42,"peers":5,"syncing":false}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, tmp, nil)
	st, err := c.GetStatus(context.Background())
	if err != nil {
		t.Fatalf("GetStatus failed after cookie rotation: %v", err)
	}
	if st.ChainHeight != 42 || calls.Load() != 2 {
		t.Fatalf("unexpected status=%+v calls=%d", st, calls.Load())
	}
}

func TestClientLockedErrorClassification(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "api.cookie"), []byte("tok"), 0o600)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusLocked)
		_, _ = w.Write([]byte(`{"error":"wallet is locked"}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, tmp, nil)
	_, err := c.WalletAddress(context.Background())
	var bErr *Error
	if !errors.As(err, &bErr) || bErr.Kind != "locked" {
		t.Fatalf("expected locked Blocknet error, got %v", err)
	}
}
