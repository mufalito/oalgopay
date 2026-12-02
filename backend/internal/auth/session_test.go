package auth

import (
	"strings"
	"testing"
	"time"
)

func TestSessionToken(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tok := MakeSessionToken(secret)
	if !CheckSessionToken(tok, secret) {
		t.Fatalf("expected valid session token")
	}
	if CheckSessionToken(tok+"x", secret) {
		t.Fatalf("expected tampered token to fail")
	}
	expired := makeSessionTokenAt(secret, time.Now().Unix()-int64(SessionTTL.Seconds())-10)
	if CheckSessionToken(expired, secret) {
		t.Fatalf("expected expired token to fail")
	}
}

func TestPasswordHashAndLegacyCompat(t *testing.T) {
	// Legacy plaintext still works
	if !VerifyPassword("legacy-plain-pw", "legacy-plain-pw") {
		t.Fatalf("expected legacy plaintext password to verify")
	}
	if VerifyPassword("wrong", "legacy-plain-pw") {
		t.Fatalf("expected wrong password to fail")
	}

	// PBKDF2 hash
	hashed, err := HashPassword("super-strong-password")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hashed, pbkdf2Prefix) {
		t.Fatalf("unexpected hash format: %q", hashed)
	}
	if !VerifyPassword("super-strong-password", hashed) {
		t.Fatalf("expected hashed password to verify")
	}
	if VerifyPassword("wrong-password", hashed) {
		t.Fatalf("expected wrong password against hash to fail")
	}
}
