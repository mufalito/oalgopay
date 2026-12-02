package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/mufalito/oalgopay/internal/api"
	"github.com/mufalito/oalgopay/internal/blocknet"
	"github.com/mufalito/oalgopay/internal/config"
	"github.com/mufalito/oalgopay/internal/db"
	"github.com/mufalito/oalgopay/internal/handle"
	"github.com/mufalito/oalgopay/internal/sse"
	"github.com/mufalito/oalgopay/internal/watcher"
	"github.com/mufalito/oalgopay/internal/webhooks"
)

func main() {
	var (
		cfgPath = flag.String("config", "config.json", "path to config.json")
		host    = flag.String("host", "", "override listen host")
		port    = flag.Int("port", 0, "override listen port")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(*cfgPath)
	bindHost := cfg.Host
	if err != nil {
		if errors.Is(err, config.ErrConfigInvalid) {
			// While unconfigured the setup wizard is unauthenticated: bind loopback
			// only unless OALGOPAY_UNCONFIGURED_BIND is explicitly set (e.g. Docker).
			bindHost = os.Getenv("OALGOPAY_UNCONFIGURED_BIND")
			if bindHost == "" {
				bindHost = "127.0.0.1"
			}
		} else {
			logger.Error("failed to load config", "err", err)
			os.Exit(1)
		}
	}

	if *host != "" {
		cfg.Host = *host
		bindHost = *host
	}
	if *port > 0 {
		cfg.Port = *port
	}
	cfg.EffectiveBind = bindHost

	sessionSecret, err := cfg.EnsureDataDir()
	if err != nil {
		logger.Error("failed to initialize data dir", "err", err)
		os.Exit(1)
	}

	store, err := db.Open(cfg.DatabasePath())
	if err != nil {
		logger.Error("failed to open sqlite db", "path", cfg.DatabasePath(), "err", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := store.SeedAPIKeys(cfg.APIToken, cfg.PayoutAPIKey, false); err != nil {
		logger.Error("failed to seed api keys", "err", err)
		os.Exit(1)
	}

	bnc := blocknet.NewClient(cfg.APIBase, cfg.DataDirCore, logger)
	broker := sse.NewBroker()
	resolver := handle.NewResolver()

	var srv *api.Server
	var w *watcher.Watcher
	wh := webhooks.NewDispatcher(
		store,
		func() string {
			if srv != nil {
				return srv.PublicBaseURLValue()
			}
			return ""
		},
		func() int64 {
			if w == nil {
				return 0
			}
			return w.ChainHeight()
		},
		logger,
	)

	w = watcher.New(
		store,
		bnc,
		wh,
		broker,
		func() string {
			if srv != nil {
				return srv.DataDirCoreValue()
			}
			return ""
		},
		cfg.WalletPasswordFile,
		logger,
	)

	srv = api.NewServer(cfg, sessionSecret, store, w, wh, broker, resolver, logger)
	listenAddr := net.JoinHostPort(bindHost, strconv.Itoa(cfg.Port))
	httpServer := &http.Server{
		Addr:              listenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go w.Run(ctx)
	go wh.Run(ctx)

	if cfg.SetupMode {
		fmt.Fprintf(os.Stderr, "starting in SETUP MODE on %s — open http://%s/setup to configure\n", listenAddr, listenAddr)
	}

	go func() {
		logger.Info("OalgoPay listening",
			"version", cfg.Version,
			"addr", listenAddr,
			"setup_mode", cfg.SetupMode,
			"db", cfg.DatabasePath(),
			"frontend", cfg.FrontendDir,
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
