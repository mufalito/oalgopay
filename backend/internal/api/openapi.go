package api

import (
	"net/http"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	snap := s.watcher.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"version":      s.getConfig().Version,
		"setup_mode":   s.isSetupMode(),
		"node_ok":      snap.NodeOK,
		"chain_height": snap.ChainHeight,
	})
}

func jsonRef(name string) map[string]any {
	return map[string]any{
		"content": map[string]any{
			"application/json": map[string]any{
				"schema": map[string]any{"$ref": "#/components/schemas/" + name},
			},
		},
	}
}

func (s *Server) handleOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	bearerSec := []map[string]any{{"BearerAuth": []any{}}}
	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "OalgoPay",
			"version":     s.getConfig().Version,
			"description": "Self-hosted Blocknet (BNT) payment gateway — Merchant API, Payouts API, Sign-in Verification API, Public Pay API, and Admin API.",
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"BearerAuth": map[string]any{
					"type":   "http",
					"scheme": "bearer",
				},
			},
			"schemas": map[string]any{
				"Error": map[string]any{
					"type":       "object",
					"properties": map[string]any{"detail": map[string]any{"type": "string"}},
				},
				"InvoiceCreateRequest": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"amount_bnt":     map[string]any{"type": "string", "example": "12.5"},
						"amount_atomic":  map[string]any{"type": "integer", "example": 1250000000},
						"label":          map[string]any{"type": "string", "example": "Order #1001"},
						"expires_in_min": map[string]any{"type": "integer", "example": 60},
						"metadata":       map[string]any{"type": "object"},
					},
				},
				"InvoiceOut": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":                     map[string]any{"type": "string", "example": "INV-ABCDEFGH"},
						"status":                 map[string]any{"type": "string", "enum": []string{"pending", "seen", "confirmed", "expired", "cancelled"}},
						"amount_atomic":          map[string]any{"type": "integer"},
						"amount_bnt":             map[string]any{"type": "string"},
						"memo":                   map[string]any{"type": "string"},
						"label":                  map[string]any{"type": []string{"string", "null"}},
						"metadata":               map[string]any{"type": "object"},
						"created_at":             map[string]any{"type": "integer"},
						"expires_at":             map[string]any{"type": "integer"},
						"paid_atomic":            map[string]any{"type": "integer"},
						"paid_bnt":               map[string]any{"type": "string"},
						"confirmations_required": map[string]any{"type": "integer"},
						"late_payment":           map[string]any{"type": "boolean"},
						"overpaid":               map[string]any{"type": "boolean"},
						"underpaid":              map[string]any{"type": "boolean"},
						"confirmed_at":           map[string]any{"type": []string{"integer", "null"}},
						"uri":                    map[string]any{"type": "string"},
						"bntpay_url":             map[string]any{"type": "string"},
						"pay_url":                map[string]any{"type": "string"},
						"qr_url":                 map[string]any{"type": "string"},
						"payments":               map[string]any{"type": "array", "items": map[string]any{"type": "object"}},
					},
				},
				"PayoutCreateRequest": map[string]any{
					"type":     "object",
					"required": []string{"address"},
					"properties": map[string]any{
						"address":         map[string]any{"type": "string"},
						"amount_bnt":      map[string]any{"type": "string", "example": "1.25"},
						"amount_atomic":   map[string]any{"type": "integer"},
						"memo":            map[string]any{"type": "string", "example": "withdrawal #77"},
						"idempotency_key": map[string]any{"type": "string", "example": "withdraw-77"},
					},
				},
				"PayoutCreatedOut": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":              map[string]any{"type": "integer"},
						"txid":            map[string]any{"type": "string"},
						"address":         map[string]any{"type": "string"},
						"amount_atomic":   map[string]any{"type": "integer"},
						"fee_atomic":      map[string]any{"type": []string{"integer", "null"}},
						"memo":            map[string]any{"type": []string{"string", "null"}},
						"idempotency_key": map[string]any{"type": "string"},
						"replayed":        map[string]any{"type": "boolean"},
					},
				},
				"SigninChallengeOut": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"nonce":      map[string]any{"type": "string"},
						"message":    map[string]any{"type": "string", "example": "oalgopay:login:9f86d081..."},
						"expires_at": map[string]any{"type": "integer"},
					},
				},
				"SigninVerifyRequest": map[string]any{
					"type":     "object",
					"required": []string{"nonce", "address", "signature"},
					"properties": map[string]any{
						"nonce":     map[string]any{"type": "string"},
						"address":   map[string]any{"type": "string"},
						"signature": map[string]any{"type": "string"},
					},
				},
				"SigninVerifiedOut": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"nonce":    map[string]any{"type": "string"},
						"address":  map[string]any{"type": "string"},
						"verified": map[string]any{"type": "boolean"},
					},
				},
			},
		},
		"paths": map[string]any{
			"/health": map[string]any{
				"get": map[string]any{"summary": "Health check", "tags": []string{"system"}, "responses": map[string]any{"200": map[string]any{"description": "OK"}}},
			},
			"/api/v1/invoices": map[string]any{
				"post": map[string]any{
					"summary": "Create invoice", "tags": []string{"merchant"}, "security": bearerSec,
					"requestBody": map[string]any{"required": true, "content": jsonRef("InvoiceCreateRequest")["content"]},
					"responses":   map[string]any{"201": mergeDesc("Created", jsonRef("InvoiceOut")), "422": mergeDesc("Validation error", jsonRef("Error"))},
				},
				"get": map[string]any{
					"summary": "List invoices", "tags": []string{"merchant"}, "security": bearerSec,
					"responses": map[string]any{"200": map[string]any{"description": "Invoice list"}},
				},
			},
			"/api/v1/invoices/{inv_id}": map[string]any{
				"get": map[string]any{
					"summary": "Get invoice", "tags": []string{"merchant"}, "security": bearerSec,
					"responses": map[string]any{"200": mergeDesc("OK", jsonRef("InvoiceOut")), "404": mergeDesc("Not found", jsonRef("Error"))},
				},
			},
			"/api/v1/invoices/{inv_id}/cancel": map[string]any{
				"post": map[string]any{
					"summary": "Cancel invoice", "tags": []string{"merchant"}, "security": bearerSec,
					"responses": map[string]any{"200": mergeDesc("Cancelled", jsonRef("InvoiceOut")), "409": mergeDesc("Not cancellable", jsonRef("Error"))},
				},
			},
			"/api/v1/payouts": map[string]any{
				"post": map[string]any{
					"summary": "Create payout (idempotent)", "tags": []string{"payouts"}, "security": bearerSec,
					"requestBody": map[string]any{"required": true, "content": jsonRef("PayoutCreateRequest")["content"]},
					"responses":   map[string]any{"201": mergeDesc("Sent or replayed", jsonRef("PayoutCreatedOut")), "422": mergeDesc("Rejected", jsonRef("Error"))},
				},
				"get": map[string]any{
					"summary": "List payouts", "tags": []string{"payouts"}, "security": bearerSec,
					"responses": map[string]any{"200": map[string]any{"description": "Payout list"}},
				},
			},
			"/api/v1/payouts/{payout_id}": map[string]any{
				"get": map[string]any{
					"summary": "Get payout", "tags": []string{"payouts"}, "security": bearerSec,
					"responses": map[string]any{"200": map[string]any{"description": "Payout"}, "404": mergeDesc("Not found", jsonRef("Error"))},
				},
			},
			"/api/v1/auth/challenge": map[string]any{
				"post": map[string]any{
					"summary": "Mint single-use sign-in challenge", "tags": []string{"signin"}, "security": bearerSec,
					"responses": map[string]any{"200": mergeDesc("Challenge", jsonRef("SigninChallengeOut"))},
				},
			},
			"/api/v1/auth/verify": map[string]any{
				"post": map[string]any{
					"summary": "Verify Blocknet wallet signature", "tags": []string{"signin"}, "security": bearerSec,
					"requestBody": map[string]any{"required": true, "content": jsonRef("SigninVerifyRequest")["content"]},
					"responses": map[string]any{
						"200": mergeDesc("Verified", jsonRef("SigninVerifiedOut")),
						"400": mergeDesc("Unknown/used/expired challenge", jsonRef("Error")),
						"401": mergeDesc("Invalid signature", jsonRef("Error")),
						"422": mergeDesc("Invalid input bounds", jsonRef("Error")),
						"429": mergeDesc("Locked out", jsonRef("Error")),
						"503": mergeDesc("Node unavailable (challenge not consumed)", jsonRef("Error")),
					},
				},
			},
			"/pay/{inv_id}/info": map[string]any{
				"get": map[string]any{"summary": "Public invoice view (JSON)", "tags": []string{"pay"}, "responses": map[string]any{"200": map[string]any{"description": "OK"}}},
			},
			"/pay/{inv_id}/qr.svg": map[string]any{
				"get": map[string]any{"summary": "Payment QR code (SVG)", "tags": []string{"pay"}, "responses": map[string]any{"200": map[string]any{"description": "SVG"}}},
			},
			"/pay/{inv_id}/status": map[string]any{
				"get": map[string]any{"summary": "Public invoice status (polling)", "tags": []string{"pay"}, "responses": map[string]any{"200": map[string]any{"description": "Status"}}},
			},
			"/pay/{inv_id}/events": map[string]any{
				"get": map[string]any{"summary": "Public invoice status stream (SSE)", "tags": []string{"pay"}, "responses": map[string]any{"200": map[string]any{"description": "text/event-stream"}}},
			},
		},
	}
	writeJSON(w, http.StatusOK, spec)
}

func mergeDesc(desc string, m map[string]any) map[string]any {
	out := map[string]any{"description": desc}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (s *Server) handleDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>OalgoPay API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => {
      SwaggerUIBundle({ url: '/openapi.json', dom_id: '#swagger-ui' });
    };
  </script>
</body>
</html>`))
}
