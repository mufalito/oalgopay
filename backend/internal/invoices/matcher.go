package invoices

import (
	"encoding/hex"
	"regexp"
	"strconv"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
)

var memoIDPattern = regexp.MustCompile(`INV-[` + IDAlphabet + `]{8}`)

// MatchEvent represents a webhook-worthy state transition produced by the pure matcher.
type MatchEvent struct {
	Event          string
	InvoiceID      string
	Payment        *db.Payment
	PreviousStatus string
}

// MatchResult is the pure output of MatchOutputs.
type MatchResult struct {
	Payments       []*db.Payment
	InvoiceUpdates map[string]db.InvoiceUpdate
	Events         []MatchEvent
}

// SweepResult is the pure output of RecomputeConfirmations.
type SweepResult struct {
	InvoiceUpdates map[string]db.InvoiceUpdate
	Events         []MatchEvent
}

// FindMemoInvoiceID decodes memoHex (hex of UTF-8) and extracts an INV-XXXXXXXX id if present.
func FindMemoInvoiceID(memoHex *string) string {
	if memoHex == nil || *memoHex == "" {
		return ""
	}
	raw, err := hex.DecodeString(*memoHex)
	if err != nil {
		return ""
	}
	return memoIDPattern.FindString(string(raw))
}

func Confirmations(blockHeight, chainHeight int64) int64 {
	if blockHeight <= 0 || chainHeight < blockHeight {
		return 0
	}
	return chainHeight - blockHeight + 1
}

func parseSettingInt(settings map[string]string, key string, def int) int {
	if settings == nil {
		return def
	}
	if v, ok := settings[key]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// MatchOutputs is a pure, I/O-free matcher over wallet outputs and current DB state.
// Matching order per output (skipping (txid, output_index) already credited):
//  1. memo: decoded memo contains an invoice id whose status is pending|seen|expired -> "memo"
//  2. amount fallback (if amount_fallback_matching == "1"): oldest pending|seen invoice with
//     amount_atomic == output amount, paid_atomic == 0, and (block_height == 0 || block_height >= created_height) -> "amount"
func MatchOutputs(
	outputs []blocknet.WalletOutput,
	chainHeight int64,
	activeInvoices []*db.Invoice,
	paymentsByInvoice map[string][]*db.Payment,
	existingKeys map[db.PaymentKey]struct{},
	settings map[string]string,
	now int64,
) MatchResult {
	required := int64(parseSettingInt(settings, "confirmations_required", 10))
	fallbackEnabled := settings["amount_fallback_matching"] == "1"

	// Scratch copies so callers' structs are not mutated unexpectedly.
	byID := make(map[string]*db.Invoice, len(activeInvoices))
	for _, inv := range activeInvoices {
		cp := *inv
		byID[inv.ID] = &cp
	}
	pays := make(map[string][]*db.Payment, len(paymentsByInvoice))
	for id, ps := range paymentsByInvoice {
		cp := make([]*db.Payment, len(ps))
		copy(cp, ps)
		pays[id] = cp
	}
	seenKeys := make(map[db.PaymentKey]struct{}, len(existingKeys))
	for k := range existingKeys {
		seenKeys[k] = struct{}{}
	}

	res := MatchResult{
		InvoiceUpdates: make(map[string]db.InvoiceUpdate),
	}

	mergeUpdate := func(invID string, u db.InvoiceUpdate) {
		cur := res.InvoiceUpdates[invID]
		if u.Status != nil {
			cur.Status = u.Status
		}
		if u.PaidAtomic != nil {
			cur.PaidAtomic = u.PaidAtomic
		}
		if u.ConfirmedAt != nil {
			cur.ConfirmedAt = u.ConfirmedAt
		}
		if u.LatePayment != nil {
			cur.LatePayment = u.LatePayment
		}
		if u.Overpaid != nil {
			cur.Overpaid = u.Overpaid
		}
		res.InvoiceUpdates[invID] = cur
	}

	for _, out := range outputs {
		key := db.PaymentKey{TxID: out.TxID, OutputIndex: out.ResolvedIndex()}
		if key.TxID == "" {
			continue
		}
		if _, exists := seenKeys[key]; exists {
			continue
		}

		amount := out.ResolvedAmount()
		blockHeight := out.BlockHeight

		var targetID, method string
		if memoInv := FindMemoInvoiceID(out.MemoHex); memoInv != "" {
			if inv, ok := byID[memoInv]; ok && (inv.Status == "pending" || inv.Status == "seen" || inv.Status == "expired") {
				targetID = memoInv
				method = "memo"
			}
		}
		if targetID == "" && fallbackEnabled && amount > 0 {
			var oldest *db.Invoice
			for _, inv := range byID {
				if (inv.Status == "pending" || inv.Status == "seen") &&
					inv.AmountAtomic == amount &&
					inv.PaidAtomic == 0 &&
					(blockHeight == 0 || blockHeight >= inv.CreatedHeight) {
					if oldest == nil || inv.CreatedAt < oldest.CreatedAt {
						oldest = inv
					}
				}
			}
			if oldest != nil {
				targetID = oldest.ID
				method = "amount"
			}
		}

		if targetID == "" {
			continue
		}

		p := &db.Payment{
			TxID:         key.TxID,
			OutputIndex:  key.OutputIndex,
			InvoiceID:    targetID,
			AmountAtomic: amount,
			BlockHeight:  blockHeight,
			MemoHex:      out.MemoHex,
			MatchedAt:    now,
			MatchMethod:  method,
		}
		res.Payments = append(res.Payments, p)
		pays[targetID] = append(pays[targetID], p)
		seenKeys[key] = struct{}{}

		inv := byID[targetID]
		statusBefore := inv.Status
		wasExpired := statusBefore == "expired"
		wasConfirmed := statusBefore == "confirmed"

		var paidTotal int64
		minConfs := int64(-1)
		for _, pay := range pays[targetID] {
			paidTotal += pay.AmountAtomic
			c := Confirmations(pay.BlockHeight, chainHeight)
			if minConfs == -1 || c < minConfs {
				minConfs = c
			}
		}
		if minConfs < 0 {
			minConfs = 0
		}
		confirmed := paidTotal >= inv.AmountAtomic && minConfs >= required

		inv.PaidAtomic = paidTotal
		u := db.InvoiceUpdate{PaidAtomic: ptr(paidTotal)}
		if wasExpired {
			inv.LatePayment = true
			u.LatePayment = ptr(true)
		}
		if !wasConfirmed && confirmed {
			inv.Status = "confirmed"
			inv.ConfirmedAt = ptr(now)
			u.Status = ptr("confirmed")
			u.ConfirmedAt = ptr(now)
			if paidTotal > inv.AmountAtomic {
				inv.Overpaid = true
				u.Overpaid = ptr(true)
			}
		} else {
			if inv.Status == "pending" {
				inv.Status = "seen"
				u.Status = ptr("seen")
			}
			if wasConfirmed && paidTotal > inv.AmountAtomic {
				inv.Overpaid = true
				u.Overpaid = ptr(true)
			}
		}
		mergeUpdate(targetID, u)

		if !wasConfirmed {
			res.Events = append(res.Events, MatchEvent{
				Event:          "payment.seen",
				InvoiceID:      targetID,
				Payment:        p,
				PreviousStatus: statusBefore,
			})
		}
		if confirmed && !wasConfirmed {
			res.Events = append(res.Events, MatchEvent{
				Event:          "invoice.confirmed",
				InvoiceID:      targetID,
				Payment:        p,
				PreviousStatus: statusBefore,
			})
		}
	}

	return res
}

// RecomputeConfirmations moves seen/expired invoices with sufficient confirmations to confirmed.
func RecomputeConfirmations(
	activeInvoices []*db.Invoice,
	paymentsByInvoice map[string][]*db.Payment,
	chainHeight int64,
	settings map[string]string,
	now int64,
) SweepResult {
	required := int64(parseSettingInt(settings, "confirmations_required", 10))
	res := SweepResult{
		InvoiceUpdates: make(map[string]db.InvoiceUpdate),
	}

	for _, inv := range activeInvoices {
		if inv.Status != "seen" && inv.Status != "expired" {
			continue
		}
		ps := paymentsByInvoice[inv.ID]
		if len(ps) == 0 {
			continue
		}
		var paidTotal int64
		minConfs := int64(-1)
		for _, p := range ps {
			paidTotal += p.AmountAtomic
			c := Confirmations(p.BlockHeight, chainHeight)
			if minConfs == -1 || c < minConfs {
				minConfs = c
			}
		}
		if paidTotal < inv.AmountAtomic || minConfs < required {
			continue
		}
		u := db.InvoiceUpdate{
			Status:      ptr("confirmed"),
			ConfirmedAt: ptr(now),
		}
		if inv.Status == "expired" {
			u.LatePayment = ptr(true)
		}
		if paidTotal > inv.AmountAtomic && !inv.Overpaid {
			u.Overpaid = ptr(true)
		}
		res.InvoiceUpdates[inv.ID] = u
		res.Events = append(res.Events, MatchEvent{
			Event:          "invoice.confirmed",
			InvoiceID:      inv.ID,
			Payment:        ps[len(ps)-1],
			PreviousStatus: inv.Status,
		})
	}
	return res
}

func ptr[T any](v T) *T {
	return &v
}
