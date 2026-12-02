package handle

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolverEd25519Verification(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	updatedAt := int64(1790000000)
	payloadBytes, _ := json.Marshal(map[string]any{
		"handle":          "alice",
		"address":         "ADDRESS_ALICE_123456",
		"updated_at_unix": updatedAt,
	})
	payloadStr := string(payloadBytes)
	sig := ed25519.Sign(priv, []byte(payloadStr))

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/blocknet-id.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"signing_pubkey": base64.StdEncoding.EncodeToString(pub),
		})
	})
	mux.HandleFunc("/resolve/alice", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"payload":    payloadStr,
			"sig":        base64.StdEncoding.EncodeToString(sig),
			"address":    "ADDRESS_ALICE_123456",
			"updated_at": updatedAt,
		})
	})
	mux.HandleFunc("/resolve/tampered", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"payload":    payloadStr + " ",
			"sig":        base64.StdEncoding.EncodeToString(sig),
			"address":    "ADDRESS_ALICE_123456",
			"updated_at": updatedAt,
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	res := NewResolver()
	res.ResolverBase = srv.URL + "/resolve"
	res.WellKnownURL = srv.URL + "/.well-known/blocknet-id.json"

	ok := res.Resolve(context.Background(), "$alice")
	if !ok.Verified || ok.Address == nil || *ok.Address != "ADDRESS_ALICE_123456" {
		t.Fatalf("expected verified handle, got %+v", ok)
	}

	bad := res.Resolve(context.Background(), "$tampered")
	if bad.Verified || bad.Error == nil {
		t.Fatalf("expected tampered handle to fail verification, got %+v", bad)
	}
}
