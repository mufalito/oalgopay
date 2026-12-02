package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
)

var idempotencyKeyRE = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,100}$`)

type payoutCreateRequest struct {
	Address        string          `json:"address"`
	AmountBNT      FlexibleDecimal `json:"amount_bnt"`
	AmountAtomic   *int64          `json:"amount_atomic"`
	Memo           *string         `json:"memo"`
	IdempotencyKey *string         `json:"idempotency_key"`
}

type payoutCreatedResponse struct {
	ID             int64   `json:"id"`
	TxID           string  `json:"txid"`
	Address        string  `json:"address"`
	AmountAtomic   int64   `json:"amount_atomic"`
	FeeAtomic      *int64  `json:"fee_atomic"`
	Memo           *string `json:"memo"`
	IdempotencyKey string  `json:"idempotency_key"`
	Replayed       bool    `json:"replayed"`
}

func (s *Server) handleCreatePayout(w http.ResponseWriter, r *http.Request) {
	var req payoutCreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body: "+err.Error())
		return
	}

	address := strings.TrimSpace(req.Address)
	if len(address) < 8 {
		writeError(w, http.StatusUnprocessableEntity, "address must be at least 8 characters")
		return
	}
	if req.Memo != nil && len(*req.Memo) > 200 {
		writeError(w, http.StatusUnprocessableEntity, "memo must be at most 200 characters")
		return
	}
	amountAtomic, err := resolveAmount(req.AmountBNT, req.AmountAtomic)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	var clientKey string
	if req.IdempotencyKey != nil && *req.IdempotencyKey != "" {
		clientKey = *req.IdempotencyKey
		if !idempotencyKeyRE.MatchString(clientKey) {
			writeError(w, http.StatusUnprocessableEntity, "idempotency_key must be 8-100 chars of A-Za-z0-9._:-")
			return
		}
	}

	attemptKey := clientKey
	if attemptKey == "" {
		attemptKey = "auto_" + randomHex(16)
	}

	// Atomically reserve the idempotency_key so concurrent retries cannot double-spend.
	reserved, won, err := s.store.ReservePayout(&db.Payout{
		CreatedAt:      time.Now().Unix(),
		Address:        address,
		AmountAtomic:   amountAtomic,
		Memo:           req.Memo,
		IdempotencyKey: attemptKey,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}

	if !won && reserved != nil {
		// Completed payout: return exact stored result with replayed: true (HTTP 201 for blocknetfaucet compat).
		if reserved.TxID != nil && *reserved.TxID != "" {
			writeJSON(w, http.StatusCreated, payoutCreatedResponse{
				ID:             reserved.ID,
				TxID:           *reserved.TxID,
				Address:        reserved.Address,
				AmountAtomic:   reserved.AmountAtomic,
				FeeAtomic:      reserved.FeeAtomic,
				Memo:           reserved.Memo,
				IdempotencyKey: clientKey,
				Replayed:       true,
			})
			return
		}
		// Previously failed payout: atomically reclaim for retry. If still in-flight ("pending"), reject with 409.
		reclaimed, err := s.store.ReclaimFailedPayout(attemptKey, address, amountAtomic, req.Memo)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if !reclaimed {
			writeError(w, http.StatusConflict, "payout with this idempotency_key is already in progress")
			return
		}
	}

	recipient := blocknet.SendRecipient{
		Address: address,
		Amount:  amountAtomic,
	}
	if req.Memo != nil && *req.Memo != "" {
		recipient.MemoText = *req.Memo
	}

	daemonKey := randomHex(16)
	sent, err := s.watcher.Client().Send(r.Context(), []blocknet.SendRecipient{recipient}, daemonKey)
	if err != nil {
		_ = s.store.UpdatePayoutError(attemptKey, err.Error())
		writeError(w, http.StatusUnprocessableEntity, "core rejected: "+err.Error())
		return
	}

	txid := sent.TxID
	_ = s.store.UpdatePayoutSent(attemptKey, &txid, sent.Fee)
	row, _ := s.store.GetPayoutByKey(attemptKey)

	resp := payoutCreatedResponse{
		TxID:           txid,
		Address:        address,
		AmountAtomic:   amountAtomic,
		FeeAtomic:      sent.Fee,
		Memo:           req.Memo,
		IdempotencyKey: attemptKey,
		Replayed:       false,
	}
	if row != nil {
		resp.ID = row.ID
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Server) handleListPayouts(w http.ResponseWriter, r *http.Request) {
	limit := parseIntQuery(r.URL.Query().Get("limit"), 25, 1, 200)
	rows, err := s.store.ListPayouts(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if rows == nil {
		rows = []*db.Payout{}
	}
	writeJSON(w, http.StatusOK, rows)
}

func (s *Server) handleGetPayout(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("payout_id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid payout id")
		return
	}
	row, err := s.store.GetPayout(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if row == nil {
		writeError(w, http.StatusNotFound, "payout not found")
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func randomHex(nBytes int) string {
	buf := make([]byte, nBytes)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
