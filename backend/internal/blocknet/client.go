package blocknet

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Error represents a structured failure talking to the local Blocknet daemon.
type Error struct {
	Message string
	Kind    string // "locked" | "unreachable" | "auth" | "restart-required" | "error"
	Status  int
}

func (e *Error) Error() string {
	return e.Message
}

// NodeClient is the interface used by watcher and API handlers so tests can
// inject a lightweight mock without running a real Blocknet daemon.
type NodeClient interface {
	GetStatus(ctx context.Context) (*StatusResponse, error)
	VerifyMessage(ctx context.Context, address, message, signature string) (bool, error)
	WalletLoad(ctx context.Context, walletPath, password string) (string, error)
	WalletAddress(ctx context.Context) (string, error)
	WalletBalance(ctx context.Context) (map[string]int64, error)
	HistoryPage(ctx context.Context, limit, offset int) (*HistoryPageResponse, error)
	Send(ctx context.Context, recipients []SendRecipient, idempotencyKey string) (*SendResponse, error)
	StreamEvents(ctx context.Context, onEvent func(event string, data map[string]any))
}

type StatusResponse struct {
	ChainHeight int64 `json:"chain_height"`
	Peers       int   `json:"peers"`
	Syncing     bool  `json:"syncing"`
	MempoolSize int   `json:"mempool_size"`
	Raw         map[string]any
}

type WalletOutput struct {
	TxID         string  `json:"txid"`
	OutputIndex  int     `json:"output_index"`
	Index        *int    `json:"index,omitempty"`
	AmountAtomic int64   `json:"amount_atomic"`
	Amount       *int64  `json:"amount,omitempty"`
	BlockHeight  int64   `json:"block_height"`
	MemoHex      *string `json:"memo_hex,omitempty"`
}

func (o WalletOutput) ResolvedIndex() int {
	if o.OutputIndex != 0 || o.Index == nil {
		return o.OutputIndex
	}
	return *o.Index
}

func (o WalletOutput) ResolvedAmount() int64 {
	if o.AmountAtomic != 0 || o.Amount == nil {
		return o.AmountAtomic
	}
	return *o.Amount
}

type HistoryPageResponse struct {
	Outputs []WalletOutput `json:"outputs"`
	Items   []WalletOutput `json:"items"`
	Total   *int           `json:"total"`
}

func (h *HistoryPageResponse) ResolvedOutputs() []WalletOutput {
	src := h.Outputs
	if len(src) == 0 {
		src = h.Items
	}
	out := make([]WalletOutput, 0, len(src))
	for _, o := range src {
		if o.TxID != "" {
			out = append(out, o)
		}
	}
	return out
}

type SendRecipient struct {
	Address  string `json:"address"`
	Amount   int64  `json:"amount"`
	MemoText string `json:"memo_text,omitempty"`
}

type SendResponse struct {
	TxID string `json:"txid"`
	Fee  *int64 `json:"fee"`
}

// Client talks to the local Blocknet daemon REST + SSE API using api.cookie.
type Client struct {
	apiBase    string
	cookiePath string
	httpClient *http.Client
	sseClient  *http.Client
	logger     *slog.Logger

	cookieMu sync.Mutex
	cookie   string
}

func NewClient(apiBase, datadir string, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		apiBase:    strings.TrimRight(apiBase, "/"),
		cookiePath: filepath.Join(datadir, "api.cookie"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
		sseClient:  &http.Client{}, // no overall timeout for SSE stream
		logger:     logger,
	}
}

func (c *Client) readCookie() (string, error) {
	raw, err := os.ReadFile(c.cookiePath)
	if err != nil {
		return "", &Error{
			Message: fmt.Sprintf("cannot read api.cookie at %s: %v", c.cookiePath, err),
			Kind:    "auth",
		}
	}
	return strings.TrimSpace(string(raw)), nil
}

func (c *Client) getCookie() (string, error) {
	c.cookieMu.Lock()
	defer c.cookieMu.Unlock()
	if c.cookie != "" {
		return c.cookie, nil
	}
	tok, err := c.readCookie()
	if err != nil {
		return "", err
	}
	c.cookie = tok
	return tok, nil
}

func (c *Client) clearCookie() {
	c.cookieMu.Lock()
	c.cookie = ""
	c.cookieMu.Unlock()
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, extraHeaders map[string]string, timeout time.Duration) ([]byte, error) {
	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = json.Marshal(body)
		if err != nil {
			return nil, &Error{Message: fmt.Sprintf("marshal request: %v", err), Kind: "error"}
		}
	}

	reqCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	for attempt := 0; attempt < 2; attempt++ {
		tok, err := c.getCookie()
		if err != nil {
			return nil, err
		}

		var reader io.Reader
		if bodyBytes != nil {
			reader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(reqCtx, method, c.apiBase+path, reader)
		if err != nil {
			return nil, &Error{Message: fmt.Sprintf("build request: %v", err), Kind: "error"}
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if bodyBytes != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, &Error{Message: fmt.Sprintf("daemon unreachable: %v", err), Kind: "unreachable"}
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, &Error{Message: fmt.Sprintf("read daemon response: %v", readErr), Kind: "unreachable"}
		}

		// Daemon restarts regenerate api.cookie: re-read once and retry once on 401.
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.clearCookie()
			continue
		}

		if resp.StatusCode >= 400 {
			detail := extractErrorDetail(respBytes)
			kind := "error"
			if strings.Contains(strings.ToLower(detail), "locked") {
				kind = "locked"
			}
			return nil, &Error{
				Message: fmt.Sprintf("%s %s -> %d: %s", method, path, resp.StatusCode, detail),
				Kind:    kind,
				Status:  resp.StatusCode,
			}
		}

		if resp.StatusCode == http.StatusNoContent || len(respBytes) == 0 {
			return nil, nil
		}
		return respBytes, nil
	}

	return nil, &Error{Message: "daemon auth retry exhausted", Kind: "auth"}
}

func extractErrorDetail(raw []byte) string {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		if e, ok := obj["error"]; ok && e != nil {
			return fmt.Sprint(e)
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

func (c *Client) GetStatus(ctx context.Context) (*StatusResponse, error) {
	raw, err := c.doJSON(ctx, http.MethodGet, "/api/status", nil, nil, 0)
	if err != nil {
		return nil, err
	}
	var st StatusResponse
	_ = json.Unmarshal(raw, &st)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	st.Raw = m
	return &st, nil
}

func (c *Client) VerifyMessage(ctx context.Context, address, message, signature string) (bool, error) {
	raw, err := c.doJSON(ctx, http.MethodPost, "/api/verify", map[string]string{
		"address":   address,
		"message":   message,
		"signature": signature,
	}, nil, 5*time.Second)
	if err != nil {
		return false, err
	}
	var out struct {
		Valid bool `json:"valid"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return false, &Error{Message: fmt.Sprintf("invalid /api/verify response: %v", err), Kind: "error"}
	}
	return out.Valid, nil
}

func (c *Client) ensureWalletFileSetting(walletPath string) {
	settingsPath := filepath.Join(filepath.Dir(c.cookiePath), "settings.json")
	settings := make(map[string]any)
	if raw, err := os.ReadFile(settingsPath); err == nil {
		_ = json.Unmarshal(raw, &settings)
	}
	absPath, err := filepath.Abs(walletPath)
	if err != nil {
		absPath = walletPath
	}
	if cur, _ := settings["wallet_file"].(string); cur != absPath {
		settings["wallet_file"] = absPath
		if data, err := json.MarshalIndent(settings, "", "  "); err == nil {
			_ = os.WriteFile(settingsPath, data, 0o600)
		}
	}
}

func (c *Client) WalletLoad(ctx context.Context, walletPath, password string) (string, error) {
	c.ensureWalletFileSetting(walletPath)
	_, err := c.doJSON(ctx, http.MethodPost, "/api/wallet/load", map[string]string{
		"path":     walletPath,
		"password": password,
	}, nil, 0)
	if err == nil {
		return "loaded", nil
	}
	var bErr *Error
	if errors.As(err, &bErr) {
		msg := strings.ToLower(bErr.Message)
		if strings.Contains(msg, "already loaded") {
			return "already-loaded", nil
		}
		if strings.Contains(msg, "file not found") || bErr.Status == http.StatusNotFound {
			return "", &Error{
				Message: "wallet_file was just configured in the core's settings.json — restart the core once, then load again",
				Kind:    "restart-required",
				Status:  bErr.Status,
			}
		}
	}
	return "", err
}

func (c *Client) WalletAddress(ctx context.Context) (string, error) {
	raw, err := c.doJSON(ctx, http.MethodGet, "/api/wallet/address", nil, nil, 0)
	if err != nil {
		return "", err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s != "" {
		return s, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		for _, k := range []string{"address", "stealth_address", "result"} {
			if v, ok := obj[k].(string); ok && v != "" {
				return v, nil
			}
		}
	}
	return "", &Error{Message: fmt.Sprintf("unexpected /api/wallet/address response: %s", string(raw)), Kind: "error"}
}

func (c *Client) WalletBalance(ctx context.Context) (map[string]int64, error) {
	raw, err := c.doJSON(ctx, http.MethodGet, "/api/wallet/balance", nil, nil, 0)
	if err != nil {
		return nil, err
	}
	var total int64
	if err := json.Unmarshal(raw, &total); err == nil {
		return map[string]int64{"total": total}, nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		out := make(map[string]int64)
		for k, v := range obj {
			if f, ok := v.(float64); ok && f == float64(int64(f)) {
				out[k] = int64(f)
			}
		}
		return out, nil
	}
	return nil, &Error{Message: fmt.Sprintf("unexpected /api/wallet/balance response: %s", string(raw)), Kind: "error"}
}

func (c *Client) HistoryPage(ctx context.Context, limit, offset int) (*HistoryPageResponse, error) {
	path := fmt.Sprintf("/api/wallet/history/page?limit=%d&offset=%d", limit, offset)
	raw, err := c.doJSON(ctx, http.MethodGet, path, nil, nil, 0)
	if err != nil {
		return nil, err
	}
	var page HistoryPageResponse
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, &Error{Message: fmt.Sprintf("invalid history page: %v", err), Kind: "error"}
	}
	return &page, nil
}

func (c *Client) Send(ctx context.Context, recipients []SendRecipient, idempotencyKey string) (*SendResponse, error) {
	raw, err := c.doJSON(ctx, http.MethodPost, "/api/wallet/send",
		map[string]any{"recipients": recipients},
		map[string]string{"Idempotency-Key": idempotencyKey},
		30*time.Second,
	)
	if err != nil {
		return nil, err
	}
	var out SendResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, &Error{Message: fmt.Sprintf("invalid send response: %v", err), Kind: "error"}
	}
	return &out, nil
}

// StreamEvents consumes /api/events SSE indefinitely until ctx is cancelled,
// reconnecting with 5s -> 60s exponential backoff.
func (c *Client) StreamEvents(ctx context.Context, onEvent func(event string, data map[string]any)) {
	backoff := 5 * time.Second
	connectedOnce := false
	warned := false

	for {
		if ctx.Err() != nil {
			return
		}
		err := c.streamOnce(ctx, func() {
			backoff = 5 * time.Second
			if warned || !connectedOnce {
				c.logger.Info("event stream connected", "api_base", c.apiBase)
			}
			connectedOnce = true
			warned = false
		}, onEvent)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if !warned {
				if connectedOnce {
					c.logger.Warn("event stream lost; reconnecting with backoff", "err", err)
				} else {
					c.logger.Info("waiting for core; retrying with backoff", "api_base", c.apiBase, "err", err)
				}
				warned = true
			} else {
				c.logger.Debug("event stream still down", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}

func (c *Client) streamOnce(ctx context.Context, onConnect func(), onEvent func(event string, data map[string]any)) error {
	tok, err := c.getCookie()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+"/api/events", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.sseClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		c.clearCookie()
		return fmt.Errorf("401 unauthorized")
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	onConnect()

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	eventName := "message"
	var dataLines []string

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(dataLines) > 0 {
				payload := make(map[string]any)
				_ = json.Unmarshal([]byte(strings.Join(dataLines, "\n")), &payload)
				onEvent(eventName, payload)
			}
			eventName = "message"
			dataLines = nil
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(line[6:])
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(line[5:]))
		}
	}
	return scanner.Err()
}
