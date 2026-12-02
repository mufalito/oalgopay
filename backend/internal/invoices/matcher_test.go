package invoices

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
)

func TestParseAndFormatAmountBNT(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		fmtWant string
	}{
		{"0.00000001", 1, "0.00000001"},
		{"1", 100_000_000, "1"},
		{"12.5", 1_250_000_000, "12.5"},
		{"12.50000000", 1_250_000_000, "12.5"},
		{"0.12345678", 12_345_678, "0.12345678"},
		{"21000000", 2_100_000_000_000_000, "21000000"},
	}
	for _, tc := range cases {
		got, err := ParseAmountBNT(tc.in)
		if err != nil {
			t.Fatalf("ParseAmountBNT(%q) unexpected err: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseAmountBNT(%q) = %d, want %d", tc.in, got, tc.want)
		}
		if f := FormatBNT(got); f != tc.fmtWant {
			t.Fatalf("FormatBNT(%d) = %q, want %q", got, f, tc.fmtWant)
		}
	}

	invalid := []string{"", "0", "-1", "0.000000001", "21000001", "abc", "1.2.3"}
	for _, s := range invalid {
		if _, err := ParseAmountBNT(s); err == nil {
			t.Fatalf("ParseAmountBNT(%q) expected error, got nil", s)
		}
	}
}

func TestMintAndValidateID(t *testing.T) {
	id := MintID()
	if !IsValidID(id) {
		t.Fatalf("minted id %q failed validation", id)
	}
	if IsValidID("INV-00000000") { // '0' not in alphabet
		t.Fatalf("expected INV-00000000 to be invalid")
	}
	if IsValidID("BAD-ABCDEFGH") {
		t.Fatalf("expected BAD prefix to be invalid")
	}
}

func TestMatchOutputsMemoAndHeightGuardedFallback(t *testing.T) {
	memoHex := hex.EncodeToString([]byte("payment for INV-ABCDEFGH thanks"))
	inv1 := &db.Invoice{
		ID:            "INV-ABCDEFGH",
		CreatedAt:     100,
		CreatedHeight: 500,
		ExpiresAt:     3700,
		AmountAtomic:  100_000_000,
		Memo:          "INV-ABCDEFGH",
		Status:        "pending",
	}
	inv2 := &db.Invoice{
		ID:            "INV-23456789",
		CreatedAt:     200,
		CreatedHeight: 600,
		ExpiresAt:     3800,
		AmountAtomic:  50_000_000,
		Memo:          "INV-23456789",
		Status:        "pending",
	}

	outputs := []blocknet.WalletOutput{
		// Memo match with enough confirmations -> confirmed
		{TxID: "tx1", OutputIndex: 0, AmountAtomic: 100_000_000, BlockHeight: 500, MemoHex: &memoHex},
		// Pre-invoice output (height 599 < inv2.CreatedHeight 600) must NOT match via amount fallback
		{TxID: "tx_old", OutputIndex: 0, AmountAtomic: 50_000_000, BlockHeight: 599},
		// Mempool output (height 0) SHOULD match inv2 via amount fallback -> seen
		{TxID: "tx_mempool", OutputIndex: 1, AmountAtomic: 50_000_000, BlockHeight: 0},
	}

	settings := map[string]string{
		"confirmations_required":   "10",
		"amount_fallback_matching": "1",
	}
	res := MatchOutputs(
		outputs,
		510,
		[]*db.Invoice{inv1, inv2},
		map[string][]*db.Payment{},
		map[db.PaymentKey]struct{}{},
		settings,
		1000,
	)

	if len(res.Payments) != 2 {
		t.Fatalf("expected 2 matched payments, got %d", len(res.Payments))
	}
	if res.Payments[0].InvoiceID != inv1.ID || res.Payments[0].MatchMethod != "memo" {
		t.Fatalf("unexpected first payment: %+v", res.Payments[0])
	}
	if res.Payments[1].InvoiceID != inv2.ID || res.Payments[1].MatchMethod != "amount" {
		t.Fatalf("unexpected second payment: %+v", res.Payments[1])
	}
	if *res.InvoiceUpdates[inv1.ID].Status != "confirmed" {
		t.Fatalf("expected inv1 confirmed, got %v", *res.InvoiceUpdates[inv1.ID].Status)
	}
	if *res.InvoiceUpdates[inv2.ID].Status != "seen" {
		t.Fatalf("expected inv2 seen, got %v", *res.InvoiceUpdates[inv2.ID].Status)
	}
}

func TestGenerateQRSVG(t *testing.T) {
	svg, err := GenerateQRSVG("blocknet://ADDRESS123456?amount=1.5&memo=INV-ABCDEFGH")
	if err != nil {
		t.Fatalf("GenerateQRSVG failed: %v", err)
	}
	if !strings.HasPrefix(string(svg), "<svg ") || !strings.Contains(string(svg), "<path ") {
		t.Fatalf("unexpected svg output: %s", string(svg))
	}
}
