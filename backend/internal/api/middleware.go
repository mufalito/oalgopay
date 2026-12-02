package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"

	"github.com/mufalito/oalgopay/internal/auth"
	"github.com/mufalito/oalgopay/internal/invoices"
)

func (s *Server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("panic recovered", "path", r.URL.Path, "panic", rec)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAPIKey(kind string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind != "payouts" && s.isSetupMode() {
			writeError(w, http.StatusForbidden, "setup required — open /setup")
			return
		}
		if kind == "payouts" || kind == "auth" {
			hasKeys, err := s.store.HasActiveAPIKeys(kind)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "database error")
				return
			}
			if !hasKeys {
				if kind == "payouts" {
					writeError(w, http.StatusForbidden, "payouts API is disabled (create a payouts key in the admin panel)")
				} else {
					writeError(w, http.StatusForbidden, "sign-in verification API is disabled (create an auth key in the admin panel)")
				}
				return
			}
		}

		token := bearerToken(r)
		if token == "" {
			if kind == "merchant" {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "invalid bearer token")
			} else if kind == "payouts" {
				writeError(w, http.StatusUnauthorized, "invalid payout API key")
			} else {
				writeError(w, http.StatusUnauthorized, "invalid auth API key")
			}
			return
		}

		key, err := s.store.VerifyAPIKey(kind, token)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "database error")
			return
		}
		if key == nil {
			if kind == "merchant" {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "invalid bearer token")
			} else if kind == "payouts" {
				writeError(w, http.StatusUnauthorized, "invalid payout API key")
			} else {
				writeError(w, http.StatusUnauthorized, "invalid auth API key")
			}
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAdminRequest(r) {
			writeError(w, http.StatusUnauthorized, "admin session required")
			return
		}
		next(w, r)
	}
}

func (s *Server) isAdminRequest(r *http.Request) bool {
	c, err := r.Cookie(auth.SessionCookie)
	if err != nil {
		return false
	}
	return auth.CheckSessionToken(c.Value, s.getSessionSecret())
}

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) < 7 || !strings.EqualFold(h[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(h[7:])
}

func (s *Server) extractClientIP(r *http.Request) string {
	if s.getConfig().TrustProxyHeaders {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first := strings.TrimSpace(strings.Split(xff, ",")[0]); first != "" {
				return first
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			return xri
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]string{"detail": detail})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

// FlexibleDecimal accepts either a JSON string ("12.5") or a JSON number (12.5).
type FlexibleDecimal struct {
	Raw string
	Set bool
}

func (f *FlexibleDecimal) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		return nil
	}
	f.Set = true
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(data, &str); err != nil {
			return err
		}
		f.Raw = str
		return nil
	}
	f.Raw = s
	return nil
}

func resolveAmount(amountBNT FlexibleDecimal, amountAtomic *int64) (int64, error) {
	hasBNT := amountBNT.Set
	hasAtomic := amountAtomic != nil
	if hasBNT == hasAtomic {
		return 0, fmt.Errorf("provide exactly one of amount_bnt, amount_atomic")
	}
	if hasBNT {
		return invoices.ParseAmountBNT(amountBNT.Raw)
	}
	if *amountAtomic <= 0 {
		return 0, fmt.Errorf("amount_atomic must be > 0")
	}
	if *amountAtomic > invoices.MaxSupplyAtoms {
		return 0, fmt.Errorf("amount_atomic exceeds max supply")
	}
	return *amountAtomic, nil
}
