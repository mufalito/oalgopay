package watcher

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
)

type mockNode struct {
	status     *blocknet.StatusResponse
	address    string
	pages      map[int]*blocknet.HistoryPageResponse
	loadCalls  int
	lastPath   string
	lastPass   string
}

func (m *mockNode) GetStatus(ctx context.Context) (*blocknet.StatusResponse, error) {
	return m.status, nil
}
func (m *mockNode) VerifyMessage(ctx context.Context, a, msg, s string) (bool, error) {
	return true, nil
}
func (m *mockNode) WalletLoad(ctx context.Context, p, pw string) (string, error) {
	m.loadCalls++
	m.lastPath = p
	m.lastPass = pw
	return "loaded", nil
}
func (m *mockNode) WalletAddress(ctx context.Context) (string, error) {
	return m.address, nil
}
func (m *mockNode) WalletBalance(ctx context.Context) (map[string]int64, error) {
	return map[string]int64{"total": 1000}, nil
}
func (m *mockNode) HistoryPage(ctx context.Context, limit, offset int) (*blocknet.HistoryPageResponse, error) {
	if p, ok := m.pages[offset]; ok {
		return p, nil
	}
	return &blocknet.HistoryPageResponse{}, nil
}
func (m *mockNode) Send(ctx context.Context, r []blocknet.SendRecipient, key string) (*blocknet.SendResponse, error) {
	return &blocknet.SendResponse{TxID: "tx_mock"}, nil
}
func (m *mockNode) StreamEvents(ctx context.Context, onEvent func(string, map[string]any)) {
	<-ctx.Done()
}

func TestExpirySweepAndWalletAutoload(t *testing.T) {
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	now := time.Now().Unix()
	_ = store.InsertInvoice(&db.Invoice{
		ID:           "INV-EXPIRED2",
		CreatedAt:    now - 7200,
		ExpiresAt:    now - 60,
		AmountAtomic: 100_000_000,
		Memo:         "INV-EXPIRED2",
		Metadata:     "{}",
		Status:       "pending",
	})

	tmp := t.TempDir()
	pwFile := filepath.Join(tmp, "wallet.pw")
	_ = os.WriteFile(pwFile, []byte("super-secret-pw\n"), 0o600)
	_ = os.WriteFile(filepath.Join(tmp, "settings.json"), []byte(`{"wallet_file":"/wallets/shop.wallet"}`), 0o600)

	node := &mockNode{
		status:  &blocknet.StatusResponse{ChainHeight: 500},
		address: "ADDRESS_MOCK_1234",
	}

	w := New(store, node, nil, nil, func() string { return tmp }, pwFile, nil)
	w.ExpirySweep()

	inv, _ := store.GetInvoice("INV-EXPIRED2")
	if inv == nil || inv.Status != "expired" {
		t.Fatalf("expected invoice to expire, got %+v", inv)
	}

	// Autoload triggers on 503 / "no wallet loaded" and throttles repeats.
	unloadedErr := &blocknet.Error{Message: "GET /api/wallet/address -> 503: no wallet loaded", Status: 503}
	w.MaybeAutoloadWallet(context.Background(), unloadedErr)
	w.MaybeAutoloadWallet(context.Background(), unloadedErr) // throttled
	if node.loadCalls != 1 || node.lastPath != "/wallets/shop.wallet" || node.lastPass != "super-secret-pw" {
		t.Fatalf("unexpected autoload calls=%d path=%q pass=%q", node.loadCalls, node.lastPath, node.lastPass)
	}
}
