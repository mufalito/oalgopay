package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/mufalito/oalgopay/internal/blocknet"
)

const (
	ChallengePrefix = "oalgopay:login:"
	ChallengeTTLS   = int64(600)
	LockoutFailures = 5
	LockoutWindowS  = int64(900)
)

type signinVerifyRequest struct {
	Nonce     string `json:"nonce"`
	Address   string `json:"address"`
	Signature string `json:"signature"`
}

func classifyVerify(valid bool, err error) string {
	if err == nil {
		if valid {
			return "valid"
		}
		return "invalid"
	}
	var bErr *blocknet.Error
	if !errors.As(err, &bErr) {
		return "infra"
	}
	if bErr.Status == 0 || bErr.Status == http.StatusTooManyRequests || bErr.Status >= 500 ||
		bErr.Kind == "unreachable" || bErr.Kind == "auth" {
		return "infra"
	}
	return "invalid"
}

func (s *Server) handleAuthChallenge(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	_ = s.store.SweepAuthChallenges(now, ChallengeTTLS, LockoutWindowS)
	nonce := randomHex(16)
	if err := s.store.CreateAuthChallenge(nonce, now); err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"nonce":      nonce,
		"message":    ChallengePrefix + nonce,
		"expires_at": now + ChallengeTTLS,
	})
}

func (s *Server) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	var req signinVerifyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "invalid JSON body")
		return
	}
	if len(req.Nonce) < 8 || len(req.Nonce) > 64 {
		writeError(w, http.StatusUnprocessableEntity, "nonce must be 8-64 characters")
		return
	}
	if len(req.Address) < 8 || len(req.Address) > 160 {
		writeError(w, http.StatusUnprocessableEntity, "address must be 8-160 characters")
		return
	}
	if len(req.Signature) < 64 || len(req.Signature) > 256 {
		writeError(w, http.StatusUnprocessableEntity, "signature must be 64-256 characters")
		return
	}

	ip := s.extractClientIP(r)
	now := time.Now().Unix()

	failures, err := s.store.CountRecentAuthFailures(ip, now-LockoutWindowS)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if failures >= LockoutFailures {
		writeError(w, http.StatusTooManyRequests, "too many failed verification attempts — retry in 15 minutes")
		return
	}

	row, err := s.store.GetAuthChallenge(req.Nonce)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if row == nil {
		writeError(w, http.StatusBadRequest, "unknown challenge")
		return
	}
	if row.UsedAt != nil {
		writeError(w, http.StatusBadRequest, "challenge already used")
		return
	}
	if now-row.CreatedAt > ChallengeTTLS {
		writeError(w, http.StatusBadRequest, "challenge expired — request a new one")
		return
	}

	valid, verifyErr := s.watcher.Client().VerifyMessage(r.Context(), req.Address, ChallengePrefix+req.Nonce, req.Signature)
	verdict := classifyVerify(valid, verifyErr)
	if verdict == "infra" {
		// No verdict: challenge NOT consumed, nothing counted against lockout.
		writeError(w, http.StatusServiceUnavailable, "verification backend unavailable — try again shortly")
		return
	}

	consumed, err := s.store.ConsumeAuthChallenge(req.Nonce, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "database error")
		return
	}
	if !consumed {
		writeError(w, http.StatusBadRequest, "challenge already used")
		return
	}

	if verdict == "invalid" {
		_ = s.store.RecordAuthFailure(ip, now)
		detail := "signature does not match"
		if verifyErr != nil {
			detail = "signature verification failed: " + verifyErr.Error()
		}
		writeError(w, http.StatusUnauthorized, detail)
		return
	}

	_ = s.store.ClearAuthFailures(ip)
	writeJSON(w, http.StatusOK, map[string]any{
		"nonce":    req.Nonce,
		"address":  req.Address,
		"verified": true,
	})
}
