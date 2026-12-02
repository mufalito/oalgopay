package watcher

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/invoices"
	"github.com/mufalito/oalgopay/internal/sse"
	"github.com/mufalito/oalgopay/internal/webhooks"
)

const (
	ActivePollInterval = 5 * time.Second
	PollInterval       = 60 * time.Second
	SweepInterval      = 30 * time.Second
	ReconcileWindow    = int64(2016)
	PageLimit          = 100
	AutoloadRetryWait  = 30 * time.Second
)

var matchableStatuses = []string{"pending", "seen", "expired"}

// Snapshot holds thread-safe runtime health reported by the watcher.
type Snapshot struct {
	ChainHeight  int64
	NodeOK       bool
	NodeError    string
	WalletLocked bool
	Address      string
	Peers        int
	Syncing      bool
}

type Watcher struct {
	store              *db.Store
	dispatcher         *webhooks.Dispatcher
	broker             *sse.Broker
	logger             *slog.Logger
	walletPasswordFile string
	datadirProvider    func() string

	clientMu sync.RWMutex
	client   blocknet.NodeClient

	watchMu sync.Mutex

	stateMu    sync.RWMutex
	state      Snapshot
	autoloadAt time.Time
}

func New(
	store *db.Store,
	client blocknet.NodeClient,
	dispatcher *webhooks.Dispatcher,
	broker *sse.Broker,
	datadirProvider func() string,
	walletPasswordFile string,
	logger *slog.Logger,
) *Watcher {
	if logger == nil {
		logger = slog.Default()
	}
	addr, _ := store.GetSetting("last_known_address", "")
	return &Watcher{
		store:              store,
		client:             client,
		dispatcher:         dispatcher,
		broker:             broker,
		logger:             logger,
		walletPasswordFile: walletPasswordFile,
		datadirProvider:    datadirProvider,
		state: Snapshot{
			NodeError: "starting",
			Address:   addr,
		},
	}
}

func (w *Watcher) SetClient(c blocknet.NodeClient) {
	w.clientMu.Lock()
	w.client = c
	w.clientMu.Unlock()
}

func (w *Watcher) Client() blocknet.NodeClient {
	w.clientMu.RLock()
	defer w.clientMu.RUnlock()
	return w.client
}

func (w *Watcher) Snapshot() Snapshot {
	w.stateMu.RLock()
	defer w.stateMu.RUnlock()
	return w.state
}

func (w *Watcher) ChainHeight() int64 {
	w.stateMu.RLock()
	defer w.stateMu.RUnlock()
	return w.state.ChainHeight
}

func (w *Watcher) setNodeErr(errStr string) {
	w.stateMu.Lock()
	w.state.NodeOK = false
	w.state.NodeError = errStr
	w.stateMu.Unlock()
}

func (w *Watcher) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		w.sseLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		w.pollLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		w.sweepLoop(ctx)
	}()
	wg.Wait()
}

func (w *Watcher) sseLoop(ctx context.Context) {
	waited := false
	for !w.Snapshot().NodeOK {
		if ctx.Err() != nil {
			return
		}
		w.Reconcile(ctx)
		if w.Snapshot().NodeOK {
			break
		}
		if !waited {
			w.logger.Info("core not ready; startup reconciliation deferred, retrying every 5s", "err", w.Snapshot().NodeError)
			waited = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}

	for ctx.Err() == nil {
		w.Client().StreamEvents(ctx, func(event string, data map[string]any) {
			w.stateMu.Lock()
			w.state.NodeOK = true
			w.state.NodeError = ""
			if h, ok := data["chain_height"].(float64); ok && h > 0 {
				w.state.ChainHeight = int64(h)
			}
			w.stateMu.Unlock()

			if isPollTriggerEvent(event) {
				if err := w.PollWallet(ctx); err != nil {
					w.setNodeErr(err.Error())
					w.logger.Warn("poll after sse event failed", "event", event, "err", err)
					w.MaybeAutoloadWallet(ctx, err)
				}
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func isPollTriggerEvent(event string) bool {
	switch event {
	case "new_block", "new_tx", "mempool", "mempool_tx", "wallet_tx", "tx":
		return true
	default:
		return false
	}
}

func (w *Watcher) hasActiveInvoices() bool {
	rows, err := w.store.ListInvoices("", []string{"pending", "seen"}, 1, 0)
	return err == nil && len(rows) > 0
}

func (w *Watcher) pollLoop(ctx context.Context) {
	for {
		interval := PollInterval
		if w.hasActiveInvoices() {
			interval = ActivePollInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
			wasOK := w.Snapshot().NodeOK
			if err := w.PollWallet(ctx); err != nil {
				w.setNodeErr(err.Error())
				if wasOK {
					w.logger.Warn("poll failed", "err", err)
				} else {
					w.logger.Debug("poll failed, core still down", "err", err)
				}
				w.MaybeAutoloadWallet(ctx, err)
			}
		}
	}
}

func (w *Watcher) sweepLoop(ctx context.Context) {
	ticker := time.NewTicker(SweepInterval)
	defer ticker.Stop()
	for {
		w.ExpirySweep()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// PollWallet performs one serialized matcher pass over page 1 of wallet history.
func (w *Watcher) PollWallet(ctx context.Context) error {
	w.watchMu.Lock()
	defer w.watchMu.Unlock()

	client := w.Client()
	status, err := client.GetStatus(ctx)
	if err != nil {
		return err
	}

	w.stateMu.Lock()
	w.state.ChainHeight = status.ChainHeight
	w.state.NodeOK = true
	w.state.NodeError = ""
	w.state.Peers = status.Peers
	w.state.Syncing = status.Syncing
	w.stateMu.Unlock()

	addr, _ := w.store.GetSetting("last_known_address", "")
	fetchedAddr, err := client.WalletAddress(ctx)
	if err != nil {
		var bErr *blocknet.Error
		if errors.As(err, &bErr) && bErr.Kind == "locked" {
			w.stateMu.Lock()
			w.state.WalletLocked = true
			w.state.NodeError = "wallet is locked (unlock in the Blocknet GUI)"
			w.stateMu.Unlock()
		} else {
			return err
		}
	} else {
		addr = fetchedAddr
		_ = w.store.SetSetting("last_known_address", addr)
		w.stateMu.Lock()
		w.state.WalletLocked = false
		w.state.Address = addr
		w.stateMu.Unlock()
	}

	page, err := client.HistoryPage(ctx, PageLimit, 0)
	if err != nil {
		return err
	}
	w.runMatcher(page.ResolvedOutputs(), status.ChainHeight)
	return nil
}

// Reconcile catches up payments that arrived while the gateway was down,
// walking wallet history newest-first up to ReconcileWindow blocks back.
func (w *Watcher) Reconcile(ctx context.Context) {
	w.watchMu.Lock()
	defer w.watchMu.Unlock()

	client := w.Client()
	status, err := client.GetStatus(ctx)
	if err != nil {
		w.setNodeErr(err.Error())
		w.logger.Debug("reconciliation deferred", "err", err)
		w.MaybeAutoloadWallet(ctx, err)
		return
	}

	chainHeight := status.ChainHeight
	w.stateMu.Lock()
	w.state.ChainHeight = chainHeight
	w.state.NodeOK = true
	w.state.NodeError = ""
	w.stateMu.Unlock()

	floor := chainHeight - ReconcileWindow
	if floor < 0 {
		floor = 0
	}

	var collected []blocknet.WalletOutput
	offset := 0
	var total *int
	for {
		page, err := client.HistoryPage(ctx, PageLimit, offset)
		if err != nil {
			w.setNodeErr(err.Error())
			w.logger.Debug("reconciliation history page failed", "err", err)
			w.MaybeAutoloadWallet(ctx, err)
			return
		}
		if total == nil && page.Total != nil {
			total = page.Total
		}
		outputs := page.ResolvedOutputs()
		if len(outputs) == 0 {
			break
		}
		var oldest int64 = -1
		for _, o := range outputs {
			if o.BlockHeight == 0 || o.BlockHeight >= floor {
				collected = append(collected, o)
			}
			if oldest == -1 || o.BlockHeight < oldest {
				oldest = o.BlockHeight
			}
		}
		offset += len(outputs)
		if oldest > 0 && oldest < floor {
			break
		}
		if total != nil && offset >= *total {
			break
		}
		if offset > 10000 {
			break
		}
	}

	w.logger.Info("reconciliation complete", "outputs", len(collected), "window_blocks", ReconcileWindow, "chain_height", chainHeight)
	w.runMatcher(collected, chainHeight)
}

func (w *Watcher) runMatcher(outputs []blocknet.WalletOutput, chainHeight int64) {
	active, err := w.store.ListInvoices("", matchableStatuses, 100000, 0)
	if err != nil || len(active) == 0 {
		return
	}

	ids := make([]string, len(active))
	for i, inv := range active {
		ids[i] = inv.ID
	}
	paysByInv, err := w.store.PaymentsForInvoices(ids)
	if err != nil {
		return
	}
	existingKeys, err := w.store.GetPaymentKeys()
	if err != nil {
		return
	}
	settings, _ := w.store.GetSettings()
	now := time.Now().Unix()

	res := invoices.MatchOutputs(outputs, chainHeight, active, paysByInv, existingKeys, settings, now)

	inserted := make(map[db.PaymentKey]struct{})
	touchedInvoices := make(map[string]struct{})
	for _, p := range res.Payments {
		ok, err := w.store.InsertPayment(p)
		if err == nil && ok {
			inserted[db.PaymentKey{TxID: p.TxID, OutputIndex: p.OutputIndex}] = struct{}{}
			touchedInvoices[p.InvoiceID] = struct{}{}
		}
	}
	for invID, upd := range res.InvoiceUpdates {
		_ = w.store.UpdateInvoice(invID, upd)
		touchedInvoices[invID] = struct{}{}
	}
	for _, ev := range res.Events {
		k := db.PaymentKey{TxID: ev.Payment.TxID, OutputIndex: ev.Payment.OutputIndex}
		if _, ok := inserted[k]; ok {
			invID := ev.InvoiceID
			prev := ev.PreviousStatus
			if w.dispatcher != nil {
				w.dispatcher.EnqueueEvent(ev.Event, &invID, &prev)
			}
		}
	}
	if len(res.Payments) > 0 {
		invList := make([]string, 0, len(touchedInvoices))
		for id := range touchedInvoices {
			invList = append(invList, id)
		}
		sort.Strings(invList)
		w.logger.Info("matched payments", "count", len(res.Payments), "invoices", strings.Join(invList, ", "))
	}

	// Confirmation sweep: payments matched below threshold confirm as blocks land.
	reloaded, err := w.store.ListInvoices("", []string{"seen", "expired"}, 100000, 0)
	if err == nil && len(reloaded) > 0 {
		reIDs := make([]string, len(reloaded))
		for i, inv := range reloaded {
			reIDs[i] = inv.ID
		}
		rePays, err := w.store.PaymentsForInvoices(reIDs)
		if err == nil {
			sweep := invoices.RecomputeConfirmations(reloaded, rePays, chainHeight, settings, now)
			for invID, upd := range sweep.InvoiceUpdates {
				_ = w.store.UpdateInvoice(invID, upd)
				touchedInvoices[invID] = struct{}{}
			}
			for _, ev := range sweep.Events {
				invID := ev.InvoiceID
				prev := ev.PreviousStatus
				if w.dispatcher != nil {
					w.dispatcher.EnqueueEvent(ev.Event, &invID, &prev)
				}
			}
			if len(sweep.InvoiceUpdates) > 0 {
				w.logger.Info("confirmed invoices via sweep", "count", len(sweep.InvoiceUpdates), "chain_height", chainHeight)
			}
		}
	}

	// Push live SSE notifications for updated invoices AND any seen invoices
	// so confirmation progress (1/10 -> 2/10 -> ...) streams live on every block.
	if w.broker != nil {
		for _, inv := range reloaded {
			if inv.Status == "seen" {
				touchedInvoices[inv.ID] = struct{}{}
			}
		}
		for invID := range touchedInvoices {
			w.publishStatus(invID, settings, chainHeight)
		}
	}
}

func (w *Watcher) ExpirySweep() {
	now := time.Now().Unix()
	stale, err := w.store.ListInvoices("", []string{"pending", "seen"}, 100000, 0)
	if err != nil {
		return
	}
	settings, _ := w.store.GetSettings()
	height := w.ChainHeight()
	for _, inv := range stale {
		if inv.IsExpired(now) {
			exp := "expired"
			prev := inv.Status
			_ = w.store.UpdateInvoice(inv.ID, db.InvoiceUpdate{Status: &exp})
			invID := inv.ID
			if w.dispatcher != nil {
				w.dispatcher.EnqueueEvent("invoice.expired", &invID, &prev)
			}
			if w.broker != nil {
				w.publishStatus(inv.ID, settings, height)
			}
			w.logger.Info("invoice expired", "invoice_id", inv.ID)
		}
	}
}

func (w *Watcher) publishStatus(invID string, settings map[string]string, chainHeight int64) {
	inv, err := w.store.GetInvoice(invID)
	if err != nil || inv == nil {
		return
	}
	pays, _ := w.store.PaymentsForInvoice(invID)
	w.broker.Publish(invID, BuildPayStatus(inv, pays, settings, chainHeight))
}

// BuildPayStatus builds the public pay status payload shared by /pay/{id}/status and SSE.
func BuildPayStatus(inv *db.Invoice, payments []*db.Payment, settings map[string]string, chainHeight int64) map[string]any {
	required := 10
	if v, ok := settings["confirmations_required"]; ok {
		var n int
		if err := json.Unmarshal([]byte(v), &n); err == nil && n > 0 {
			required = n
		}
	}
	var minConfs int64
	if len(payments) > 0 {
		minConfs = -1
		for _, p := range payments {
			c := invoices.Confirmations(p.BlockHeight, chainHeight)
			if minConfs == -1 || c < minConfs {
				minConfs = c
			}
		}
	}
	payOut := make([]map[string]any, 0, len(payments))
	for _, p := range payments {
		payOut = append(payOut, map[string]any{
			"txid":          p.TxID,
			"tx_url":        invoices.ExplorerTxURL(p.TxID),
			"amount_atomic": p.AmountAtomic,
			"amount_bnt":    invoices.FormatBNT(p.AmountAtomic),
			"confirmations": invoices.Confirmations(p.BlockHeight, chainHeight),
		})
	}
	return map[string]any{
		"id":                     inv.ID,
		"status":                 inv.Status,
		"paid_atomic":            inv.PaidAtomic,
		"paid_bnt":               invoices.FormatBNT(inv.PaidAtomic),
		"confirmations":          minConfs,
		"confirmations_required": required,
		"expires_at":             inv.ExpiresAt,
		"late_payment":           inv.LatePayment,
		"overpaid":               inv.Overpaid,
		"underpaid":              inv.PaidAtomic > 0 && inv.PaidAtomic < inv.AmountAtomic,
		"payments":               payOut,
	}
}

// MaybeAutoloadWallet reloads the wallet when the core reports it unloaded and
// OALGOPAY_WALLET_PASSWORD_FILE is configured. Password is read once per attempt,
// forwarded, and never stored or logged.
func (w *Watcher) MaybeAutoloadWallet(ctx context.Context, err error) {
	if w.walletPasswordFile == "" || !isWalletUnloaded(err) {
		return
	}
	now := time.Now()
	w.stateMu.Lock()
	if !w.autoloadAt.IsZero() && now.Sub(w.autoloadAt) < AutoloadRetryWait {
		w.stateMu.Unlock()
		return
	}
	w.autoloadAt = now
	w.stateMu.Unlock()

	datadir := ""
	if w.datadirProvider != nil {
		datadir = w.datadirProvider()
	}
	walletPath := coreWalletFile(datadir)
	if walletPath == "" {
		w.logger.Warn("wallet auto-load: no wallet_file configured in settings.json — load once via wizard/panel first", "datadir", datadir)
		return
	}
	pwBytes, readErr := os.ReadFile(w.walletPasswordFile)
	if readErr != nil {
		w.logger.Warn("wallet auto-load: cannot read password file", "path", w.walletPasswordFile, "err", readErr)
		return
	}
	password := strings.TrimSpace(string(pwBytes))
	result, loadErr := w.Client().WalletLoad(ctx, walletPath, password)
	if loadErr != nil {
		w.logger.Warn("wallet auto-load failed", "err", loadErr)
		return
	}
	w.logger.Info("wallet auto-loaded — payment processing resumed", "result", result)
}

func isWalletUnloaded(err error) bool {
	if err == nil {
		return false
	}
	if strings.Contains(strings.ToLower(err.Error()), "no wallet loaded") {
		return true
	}
	var bErr *blocknet.Error
	return errors.As(err, &bErr) && bErr.Status == http.StatusServiceUnavailable
}

func coreWalletFile(datadir string) string {
	if datadir == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(datadir, "settings.json"))
	if err != nil {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	s, _ := obj["wallet_file"].(string)
	return strings.TrimSpace(s)
}
