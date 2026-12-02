package handle

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	DefaultResolverBase = "https://blocknet.id/api/v1/resolve"
	DefaultWellKnownURL = "https://blocknet.id/.well-known/blocknet-id.json"
	DefaultCacheTTL     = 60 * time.Second
)

type Result struct {
	Handle    string  `json:"handle"`
	Address   *string `json:"address"`
	Verified  bool    `json:"verified"`
	UpdatedAt *int64  `json:"updated_at"`
	Error     *string `json:"error"`
}

type cacheEntry struct {
	expiresAt time.Time
	result    Result
}

type Resolver struct {
	ResolverBase string
	WellKnownURL string
	CacheTTL     time.Duration
	HTTPClient   *http.Client

	mu    sync.Mutex
	cache map[string]cacheEntry
}

func NewResolver() *Resolver {
	return &Resolver{
		ResolverBase: DefaultResolverBase,
		WellKnownURL: DefaultWellKnownURL,
		CacheTTL:     DefaultCacheTTL,
		HTTPClient:   &http.Client{Timeout: 10 * time.Second},
		cache:        make(map[string]cacheEntry),
	}
}

// Resolve resolves $handle via blocknet.id and verifies its Ed25519 signature.
// Never panics or returns an error; outages/mismatches are reported in Result.Error.
func (r *Resolver) Resolve(ctx context.Context, rawHandle string) Result {
	clean := strings.TrimPrefix(strings.TrimSpace(rawHandle), "$")
	now := time.Now()

	r.mu.Lock()
	if entry, ok := r.cache[clean]; ok && entry.expiresAt.After(now) {
		r.mu.Unlock()
		return entry.result
	}
	r.mu.Unlock()

	res := Result{
		Handle:   "$" + clean,
		Verified: false,
	}

	if err := r.fetchAndVerify(ctx, clean, &res); err != nil {
		msg := err.Error()
		res.Error = &msg
	}

	r.mu.Lock()
	r.cache[clean] = cacheEntry{
		expiresAt: now.Add(r.CacheTTL),
		result:    res,
	}
	r.mu.Unlock()
	return res
}

func (r *Resolver) fetchAndVerify(ctx context.Context, clean string, res *Result) error {
	envURL := strings.TrimRight(r.ResolverBase, "/") + "/" + clean
	envBytes, err := r.get(ctx, envURL)
	if err != nil {
		return fmt.Errorf("resolver unreachable")
	}
	wkBytes, err := r.get(ctx, r.WellKnownURL)
	if err != nil {
		return fmt.Errorf("resolver unreachable")
	}

	var envelope struct {
		Payload   string `json:"payload"`
		Sig       string `json:"sig"`
		Address   string `json:"address"`
		UpdatedAt *int64 `json:"updated_at"`
	}
	if err := json.Unmarshal(envBytes, &envelope); err != nil {
		return fmt.Errorf("invalid envelope json: %w", err)
	}
	var wellKnown struct {
		SigningPubkey string `json:"signing_pubkey"`
	}
	if err := json.Unmarshal(wkBytes, &wellKnown); err != nil {
		return fmt.Errorf("invalid well-known json: %w", err)
	}
	if envelope.Payload == "" || envelope.Sig == "" || wellKnown.SigningPubkey == "" {
		return fmt.Errorf("resolver response missing payload/sig/pubkey")
	}

	pubBytes, err := base64.StdEncoding.DecodeString(wellKnown.SigningPubkey)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid signing_pubkey")
	}
	sigBytes, err := base64.StdEncoding.DecodeString(envelope.Sig)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return fmt.Errorf("invalid signature encoding")
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(envelope.Payload), sigBytes) {
		return fmt.Errorf("ed25519 signature verification failed")
	}

	var payloadObj struct {
		Handle        string `json:"handle"`
		Address       string `json:"address"`
		UpdatedAtUnix *int64 `json:"updated_at_unix"`
	}
	if err := json.Unmarshal([]byte(envelope.Payload), &payloadObj); err != nil {
		return fmt.Errorf("invalid payload json: %w", err)
	}
	if payloadObj.Handle != clean {
		return fmt.Errorf("payload handle mismatch")
	}
	if payloadObj.Address != envelope.Address {
		return fmt.Errorf("payload/envelope address mismatch")
	}
	if (payloadObj.UpdatedAtUnix == nil) != (envelope.UpdatedAt == nil) ||
		(payloadObj.UpdatedAtUnix != nil && *payloadObj.UpdatedAtUnix != *envelope.UpdatedAt) {
		return fmt.Errorf("payload/envelope updated_at mismatch")
	}

	addr := envelope.Address
	res.Address = &addr
	res.Verified = true
	res.UpdatedAt = envelope.UpdatedAt
	return nil
}

func (r *Resolver) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := r.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	var buf []byte
	tmp := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if len(buf) > 1<<20 {
				return nil, fmt.Errorf("response too large")
			}
		}
		if rerr != nil {
			break
		}
	}
	return buf, nil
}
