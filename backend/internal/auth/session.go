package auth

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	SessionCookie   = "oalgopay_session"
	SessionTTL      = 12 * time.Hour
	pbkdf2Prefix    = "pbkdf2_sha256$"
	pbkdf2Iters     = 210_000
	pbkdf2KeyLength = 32
)

func MakeSessionToken(secret []byte) string {
	return makeSessionTokenAt(secret, time.Now().Unix())
}

func makeSessionTokenAt(secret []byte, now int64) string {
	exp := strconv.FormatInt(now+int64(SessionTTL.Seconds()), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(exp))
	return exp + "." + hex.EncodeToString(mac.Sum(nil))
}

func CheckSessionToken(token string, secret []byte) bool {
	if token == "" || len(secret) == 0 {
		return false
	}
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return false
	}
	expStr, sigHex := parts[0], parts[1]
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(expStr))
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(sigHex), []byte(expected)) {
		return false
	}
	return exp > time.Now().Unix()
}

// HashPassword hashes a plaintext password with PBKDF2-HMAC-SHA256 using Go's stdlib.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iters, pbkdf2KeyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d$%s$%s", pbkdf2Prefix, pbkdf2Iters, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

// VerifyPassword checks candidate against stored. Supports both PBKDF2-hashed
// passwords and legacy plaintext admin_password values from existing config.json files.
func VerifyPassword(candidate, stored string) bool {
	if stored == "" {
		return false
	}
	if !strings.HasPrefix(stored, pbkdf2Prefix) {
		return subtle.ConstantTimeCompare([]byte(candidate), []byte(stored)) == 1
	}
	parts := strings.Split(stored, "$")
	if len(parts) != 4 {
		return false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 10000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	expectedDK, err := hex.DecodeString(parts[3])
	if err != nil || len(expectedDK) == 0 {
		return false
	}
	dk, err := pbkdf2.Key(sha256.New, candidate, salt, iters, len(expectedDK))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expectedDK) == 1
}
