package invoices

import (
	"encoding/json"
	"strings"

	"github.com/mufalito/oalgopay/internal/db"
)

type PaymentJSON struct {
	TxID          string `json:"txid"`
	TxURL         string `json:"tx_url"`
	OutputIndex   int    `json:"output_index"`
	AmountAtomic  int64  `json:"amount_atomic"`
	AmountBNT     string `json:"amount_bnt"`
	BlockHeight   int64  `json:"block_height"`
	Confirmations int64  `json:"confirmations"`
	MatchedAt     int64  `json:"matched_at"`
	MatchMethod   string `json:"match_method"`
}

type InvoiceJSON struct {
	ID                    string         `json:"id"`
	Status                string         `json:"status"`
	AmountAtomic          int64          `json:"amount_atomic"`
	AmountBNT             string         `json:"amount_bnt"`
	Memo                  string         `json:"memo"`
	Label                 *string        `json:"label"`
	Metadata              map[string]any `json:"metadata"`
	CreatedAt             int64          `json:"created_at"`
	ExpiresAt             int64          `json:"expires_at"`
	PaidAtomic            int64          `json:"paid_atomic"`
	PaidBNT               string         `json:"paid_bnt"`
	ConfirmationsRequired int            `json:"confirmations_required"`
	LatePayment           bool           `json:"late_payment"`
	Overpaid              bool           `json:"overpaid"`
	Underpaid             bool           `json:"underpaid"`
	ConfirmedAt           *int64         `json:"confirmed_at"`
	URI                   string         `json:"uri"`
	BNTPayURL             string         `json:"bntpay_url"`
	PayURL                string         `json:"pay_url"`
	QRURL                 string         `json:"qr_url"`
	Payments              []PaymentJSON  `json:"payments"`
}

// ToJSON produces the exact InvoiceOut JSON contract shared by the Merchant API,
// Admin API, and Webhook payloads.
func ToJSON(
	inv *db.Invoice,
	payments []*db.Payment,
	settings map[string]string,
	publicBaseURL string,
	address string,
	chainHeight int64,
) InvoiceJSON {
	required := parseSettingInt(settings, "confirmations_required", 10)
	handle := settings["display_handle"]
	base := strings.TrimRight(publicBaseURL, "/")

	meta := make(map[string]any)
	if inv.Metadata != "" {
		_ = json.Unmarshal([]byte(inv.Metadata), &meta)
	}

	payList := make([]PaymentJSON, 0, len(payments))
	for _, p := range payments {
		payList = append(payList, PaymentJSON{
			TxID:          p.TxID,
			TxURL:         ExplorerTxURL(p.TxID),
			OutputIndex:   p.OutputIndex,
			AmountAtomic:  p.AmountAtomic,
			AmountBNT:     FormatBNT(p.AmountAtomic),
			BlockHeight:   p.BlockHeight,
			Confirmations: Confirmations(p.BlockHeight, chainHeight),
			MatchedAt:     p.MatchedAt,
			MatchMethod:   p.MatchMethod,
		})
	}

	return InvoiceJSON{
		ID:                    inv.ID,
		Status:                inv.Status,
		AmountAtomic:          inv.AmountAtomic,
		AmountBNT:             FormatBNT(inv.AmountAtomic),
		Memo:                  inv.Memo,
		Label:                 inv.Label,
		Metadata:              meta,
		CreatedAt:             inv.CreatedAt,
		ExpiresAt:             inv.ExpiresAt,
		PaidAtomic:            inv.PaidAtomic,
		PaidBNT:               FormatBNT(inv.PaidAtomic),
		ConfirmationsRequired: required,
		LatePayment:           inv.LatePayment,
		Overpaid:              inv.Overpaid,
		Underpaid:             inv.PaidAtomic > 0 && inv.PaidAtomic < inv.AmountAtomic,
		ConfirmedAt:           inv.ConfirmedAt,
		URI:                   InvoiceURI(address, inv.AmountAtomic, inv.Memo),
		BNTPayURL:             BNTPayURL(handle, address, inv.AmountAtomic, inv.Memo),
		PayURL:                base + "/pay/" + inv.ID,
		QRURL:                 base + "/pay/" + inv.ID + "/qr.svg",
		Payments:              payList,
	}
}
